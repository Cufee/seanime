package torrentutil

import (
	"context"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func newTestTorrent(t *testing.T) (*torrent.Torrent, *torrent.File) {
	t.Helper()

	const (
		pieceLen = int64(1 << 20)
		pieces   = 256
	)

	infoBytes, err := bencode.Marshal(metainfo.Info{
		Name:        t.Name() + ".mkv",
		Length:      pieceLen * pieces,
		PieceLength: pieceLen,
		Pieces:      make([]byte, metainfo.HashSize*pieces),
	})
	require.NoError(t, err)

	cfg := torrent.TestingConfig(t)
	cfg.DisableTCP = true
	cfg.DisableUTP = true
	client, err := torrent.NewClient(cfg)
	require.NoError(t, err)

	tor, err := client.AddTorrent(&metainfo.MetaInfo{InfoBytes: infoBytes})
	require.NoError(t, err)
	<-tor.GotInfo()
	require.Len(t, tor.Files(), 1)

	file := tor.Files()[0]
	file.Download()
	// Wait for initial piece storage completion checks so effectivePriority() reflects priorities.
	require.Eventually(t, func() bool {
		return tor.Piece(0).State().Ok && tor.Piece(pieces-1).State().Ok
	}, 2*time.Second, 5*time.Millisecond)

	t.Cleanup(func() {
		tor.Drop()
		client.Close()
	})

	return tor, file
}

func TestPriorityManagerOnlyUpdatesActiveWindows(t *testing.T) {
	tor, file := newTestTorrent(t)
	logger := zerolog.Nop()
	pm := &priorityManager{
		readers:   make(map[string]*readerInfo),
		torrent:   tor,
		file:      file,
		logger:    &logger,
		createdAt: time.Now().Add(-2 * time.Minute),
		set:       make(map[int64]torrent.PiecePriority),
	}

	const farPiece = 200
	pm.registerReader("reader", 0)
	require.NotContains(t, pm.set, int64(farPiece))
	require.Equal(t, torrent.PiecePriorityNow, pm.set[0])

	pm.updateReaderPosition("reader", 128<<20)
	require.NotContains(t, pm.set, int64(0))
	require.Equal(t, torrent.PiecePriorityNow, pm.set[127])

	pm.unregisterReader("reader")
	require.Empty(t, pm.set)
}

func TestReadSeekerStopsOnContextCancel(t *testing.T) {
	tor, file := newTestTorrent(t)
	reader := NewReadSeeker(tor, file)
	ctx, cancel := context.WithCancel(context.Background())
	reader.SetContext(ctx)

	result := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		result <- err
	}()

	cancel()

	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("expected torrent read to stop")
	}

	require.NoError(t, reader.Close())
	require.NoError(t, reader.Close())
}

func TestPrioritizeDownloadPiecesPrioritizesTrailingMetadataAtNow(t *testing.T) {
	tor, file := newTestTorrent(t)
	PrioritizeDownloadPieces(tor, file, nil)

	// Critical head (pieces 0..1) and final 1 MiB (piece 255) must both be Now;
	// remaining head buffer (pieces 2..8) is Next so it does not delay piece 255.
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(0).State().Priority)
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(1).State().Priority)
	require.Equal(t, torrent.PiecePriorityNext, tor.Piece(2).State().Priority)
	require.Equal(t, torrent.PiecePriorityNext, tor.Piece(8).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(9).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(32).State().Priority)
	require.Equal(t, torrent.PiecePriorityNormal, tor.Piece(100).State().Priority)
	require.Equal(t, torrent.PiecePriorityHigh, tor.Piece(252).State().Priority)
	require.Equal(t, torrent.PiecePriorityHigh, tor.Piece(254).State().Priority)
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(255).State().Priority)
}

func TestPriorityManagerPreservesIncompleteTailDuringStartup(t *testing.T) {
	tor, file := newTestTorrent(t)
	logger := zerolog.Nop()
	pm := &priorityManager{
		readers:   make(map[string]*readerInfo),
		torrent:   tor,
		file:      file,
		logger:    &logger,
		createdAt: time.Now(), // startup window active
		set:       make(map[int64]torrent.PiecePriority),
	}

	pm.registerReader("reader-head", 0)
	require.Equal(t, torrent.PiecePriorityNow, pm.set[0])
	require.Equal(t, torrent.PiecePriorityNow, pm.set[255])
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(255).State().Priority)
}

func TestPrioritizeRangeRequestPiecesSeparatesNextAndReadaheadAndPreservesTail(t *testing.T) {
	tor, file := newTestTorrent(t)
	PrioritizeDownloadPieces(tor, file, nil)

	PrioritizeRangeRequestPieces("bytes=0-", tor, file, nil)

	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(0).State().Priority)
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(9).State().Priority)
	require.Equal(t, torrent.PiecePriorityNext, tor.Piece(10).State().Priority)
	require.Equal(t, torrent.PiecePriorityNext, tor.Piece(109).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(110).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(209).State().Priority)
	// Final tail piece must remain Now (not demoted to Normal by range prioritization).
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(255).State().Priority)
}

func TestPrioritizePreloadPiecesOnlyDownloadsHeadAndTail(t *testing.T) {
	tor, file := newTestTorrent(t)

	PrioritizePreloadPieces(tor, file, false, nil)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(0).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(8).State().Priority)
	require.Equal(t, torrent.PiecePriorityNone, tor.Piece(100).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, tor.Piece(255).State().Priority)

	PrioritizePreloadPieces(tor, file, true, nil)
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(0).State().Priority)
	require.Equal(t, torrent.PiecePriorityNone, tor.Piece(100).State().Priority)
	require.Equal(t, torrent.PiecePriorityNow, tor.Piece(255).State().Priority)
}
