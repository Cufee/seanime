package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"seanime/internal/core"
	"seanime/internal/database/db"
	"seanime/internal/library/anime"
	"seanime/internal/util"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutoSelectMediaFilterHandlers(t *testing.T) {
	database, err := db.NewDatabase(t.TempDir(), "test-autoselect-handlers", util.NewLogger())
	require.NoError(t, err)

	h := &Handler{App: &core.App{Database: database}}
	e := echo.New()

	// 1. GET before any filter exists returns empty filter for mediaId
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auto-select/media-filter/16498", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("16498")
	require.NoError(t, h.HandleGetAutoSelectMediaFilter(c))
	require.Equal(t, http.StatusOK, rec.Code)

	var getResp struct {
		Data anime.AutoSelectMediaFilter `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &getResp))
	assert.Equal(t, uint(0), getResp.Data.DbID)
	assert.Equal(t, 16498, getResp.Data.MediaId)
	assert.Empty(t, getResp.Data.DubLanguage)

	// 2. POST saves per-anime filter
	saveBody := `{"filter":{"mediaId":16498,"dubLanguage":"en","multipleAudioPreference":"only","releaseGroups":["EMBER"]}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auto-select/media-filter", strings.NewReader(saveBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	require.NoError(t, h.HandleSaveAutoSelectMediaFilter(e.NewContext(req, rec)))
	require.Equal(t, http.StatusOK, rec.Code)

	var saveResp struct {
		Data anime.AutoSelectMediaFilter `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &saveResp))
	assert.NotZero(t, saveResp.Data.DbID)
	assert.Equal(t, 16498, saveResp.Data.MediaId)
	assert.Equal(t, "en", saveResp.Data.DubLanguage)
	assert.Equal(t, anime.AutoSelectPreferenceOnly, saveResp.Data.MultipleAudioPreference)
	assert.Equal(t, []string{"EMBER"}, saveResp.Data.ReleaseGroups)

	// 3. DELETE removes per-anime filter
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/auto-select/media-filter/16498", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("16498")
	require.NoError(t, h.HandleDeleteAutoSelectMediaFilter(c))
	require.Equal(t, http.StatusOK, rec.Code)

	// 4. Subsequent GET returns empty filter again
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auto-select/media-filter/16498", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("16498")
	require.NoError(t, h.HandleGetAutoSelectMediaFilter(c))
	require.Equal(t, http.StatusOK, rec.Code)

	getResp = struct {
		Data anime.AutoSelectMediaFilter `json:"data"`
	}{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &getResp))
	assert.Equal(t, uint(0), getResp.Data.DbID)
	assert.Empty(t, getResp.Data.DubLanguage)
}
