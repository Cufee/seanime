package torrentstream

import (
	"context"
	"seanime/internal/library/anime"
	"seanime/internal/mediacore"
	"seanime/internal/mediaplayers/mediaplayer"
	"seanime/internal/player"
	"strconv"
	"time"
)

type (
	playback struct {
		mediaPlayerCtxCancelFunc context.CancelFunc
		// Stores the video duration returned by the media player
		// When this is greater than 0, the video is considered to be playing
		currentVideoDuration int
	}
)

func (r *Repository) resetPreloadFlag() {
	settings, ok := r.settings.Get()
	if !ok {
		r.shouldPreloadStream.Store(false)
		return
	}
	r.shouldPreloadStream.Store(settings.PreloadNextStream)
}

func (r *Repository) listenToMediaPlayerEvents() {
	r.mediaPlayerRepositorySubscriber = r.mediaPlayerRepository.Subscribe("torrentstream")

	if r.playback.mediaPlayerCtxCancelFunc != nil {
		r.playback.mediaPlayerCtxCancelFunc()
	}

	var ctx context.Context
	ctx, r.playback.mediaPlayerCtxCancelFunc = context.WithCancel(context.Background())

	go func(ctx context.Context) {
		for {
			select {
			case <-ctx.Done():
				r.logger.Debug().Msg("torrentstream: Media player context cancelled")
				return
			case event := <-r.mediaPlayerRepositorySubscriber.EventCh:
				switch e := event.(type) {
				case mediaplayer.StreamingTrackingStartedEvent:
					// Reset the current video duration, as the video has stopped
					// DEVNOTE: This is changed in client.go as well when the duration is updated over 0
					r.playback.currentVideoDuration = 0
					r.resetPreloadFlag()
				case mediaplayer.StreamingVideoCompletedEvent:
				case mediaplayer.StreamingTrackingStoppedEvent:
					if r.client.currentTorrent.IsPresent() {
						go func() {
							defer func() {
								if r := recover(); r != nil {
								}
							}()
							r.logger.Debug().Msg("torrentstream: Media player stopped event received")
							// Stop the stream
							_ = r.StopStream()
						}()
					}
				case mediaplayer.StreamingPlaybackStatusEvent:
					go func() {
						if e.Status != nil && r.client.currentTorrent.IsPresent() {
							r.client.mediaPlayerPlaybackStatusCh <- e.Status
						}
						if r.shouldPreloadStream.Load() && e.Status.CompletionPercentage >= 0.5 {
							r.shouldPreloadStream.Store(false)
							r.sendStateEvent(eventPreloadNextStream)
						}
					}()
				}
			}
		}
	}(ctx)
}

func (r *Repository) listenToMediacoreEvents() {
	if r.mediacoreCoordinator == nil {
		return
	}
	r.mediacoreCoordinator.Unsubscribe("torrentstream")
	r.logger.Trace().Msg("torrentstream: Subscribing to mediacore events")
	subscriber := r.mediacoreCoordinator.Subscribe("torrentstream")

	go func(sub *mediacore.Subscriber) {
		defer func() {
			r.logger.Trace().Msg("torrentstream: Stopping mediacore listener")
		}()
		for e := range sub.Events() {
			key := e.GetSessionKey()

			playbackState, ok := r.mediacoreCoordinator.GetActivePlaybackState()
			if !ok || playbackState.PlaybackInfo.PlaybackType != player.PlaybackTypeTorrent {
				continue
			}

			playbackID, clientID, ok := r.directStreamManager.GetCurrentPlaybackIdentity()
			if !ok {
				continue
			}
			if clientID != "" && key.ClientID != "" && key.ClientID != clientID {
				continue
			}
			if playbackID != "" && key.PlaybackID != "" && key.PlaybackID != playbackID {
				continue
			}

			switch event := e.(type) {
			case *player.PlaybackLoadedEvent:
				r.logger.Debug().Msg("torrentstream: PlaybackLoaded event received")
				r.playback.currentVideoDuration = 0
				r.resetPreloadFlag()
			case *player.LoadedMetadataEvent:
				go func() {
					if r.client.currentFile.IsPresent() && r.playback.currentVideoDuration == 0 {
						if event.Duration > 0 {
							r.logger.Debug().Msg("torrentstream: Media player started playing the video, sending event")
							r.sendStateEvent(eventTorrentStartedPlaying)
							r.playback.currentVideoDuration = int(event.Duration)
							r.resetPreloadFlag()
						}
					}
				}()
			case *player.StatusEvent:
				if event.Duration > 0 && event.CurrentTime/event.Duration >= 0.5 && r.shouldPreloadStream.Load() {
					r.shouldPreloadStream.Store(false)
					r.sendStateEvent(eventPreloadNextStream)
				}
			case *player.TerminatedEvent:
				r.logger.Debug().Msg("torrentstream: Playback terminated event received")
				r.playback.currentVideoDuration = 0
			}
		}
	}(subscriber)
}

// OnContinuityProgress triggers server-side next-episode preloading for externalPlayerLink
// clients (such as Apple TV / iOS players) that report progress via PATCH /api/v1/continuity/item
// rather than mediacore or desktop mediaplayer sockets.
func (r *Repository) OnContinuityProgress(mediaId int, episodeNumber int, currentTime float64, duration float64) {
	if r == nil || !r.IsEnabled() || mediaId <= 0 || episodeNumber <= 0 || duration <= 0 {
		return
	}
	if currentTime/duration < 0.5 || !r.shouldPreloadStream.Load() {
		return
	}

	prev, ok := r.GetPreviousStreamOptions()
	if !ok || prev == nil || prev.MediaId != mediaId || prev.EpisodeNumber != episodeNumber {
		return
	}
	if prev.PlaybackType != PlaybackTypeExternalPlayerLink || !prev.AutoSelect {
		return
	}

	if !r.shouldPreloadStream.CompareAndSwap(true, false) {
		return
	}

	nextEpisodeNum := episodeNumber + 1
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		media, animeMetadata, err := r.GetMediaInfo(ctx, mediaId)
		if err != nil || media == nil {
			return
		}

		// Determine whether a next episode actually exists and resolve its AniDB episode key.
		nextAniDBEpisode := ""
		ec, ecErr := anime.NewEpisodeCollection(anime.NewEpisodeCollectionOptions{
			AnimeMetadata:       animeMetadata,
			Media:               media.ToBaseAnime(),
			MetadataProviderRef: r.metadataProviderRef,
		})
		if ecErr == nil && ec != nil {
			if nextEp, found := ec.FindEpisodeByNumber(nextEpisodeNum); found && nextEp != nil {
				nextAniDBEpisode = nextEp.AniDBEpisode
			} else {
				// No next episode in this season
				return
			}
		} else {
			if total := media.GetTotalEpisodeCount(); total > 0 && nextEpisodeNum > total {
				return
			}
			nextAniDBEpisode = strconv.Itoa(nextEpisodeNum)
		}

		if nextAniDBEpisode == "" {
			nextAniDBEpisode = strconv.Itoa(nextEpisodeNum)
		}

		nextOpts := &StartStreamOptions{
			MediaId:       mediaId,
			EpisodeNumber: nextEpisodeNum,
			AniDBEpisode:  nextAniDBEpisode,
			AutoSelect:    true,
			ClientId:      prev.ClientId,
			PlaybackType:  prev.PlaybackType,
			UserAgent:     prev.UserAgent,
		}
		nextOpts.SetMedia(media.ToBaseAnime())

		if err := r.PreloadStream(ctx, nextOpts); err != nil {
			r.logger.Debug().Err(err).Int("mediaId", mediaId).Int("nextEpisode", nextEpisodeNum).Msg("torrentstream: Continuity-triggered preload did not complete")
		}
	}()
}
