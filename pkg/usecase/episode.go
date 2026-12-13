package usecase

import (
	"context"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
)

type ListEpisodesRequest struct {
	Limit    int
	Offset   int
	SeasonID string
	SeriesID string
}

type ListEpisodesResponse struct {
	Episodes entity.Episodes
	Series   entity.SeriesMulti
	Seasons  entity.Seasons
}

func (u *UsecaseImpl) ListEpisodes(ctx context.Context, req *ListEpisodesRequest) (*ListEpisodesResponse, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.UsecaseImpl#ListEpisodes")
	defer seg.Close(nil)

	params := &repository.ListEpisodesParams{
		Limit:    req.Limit,
		Offset:   req.Offset,
		SeasonID: req.SeasonID,
	}
	episodes, err := u.db.Episode.List(ctx, params)
	if err != nil {
		return nil, errcode.New(err)
	}

	//--------------------------------------------
	// ① IDを集める（DBには聞かない）
	seriesIDs := make([]string, 0, len(episodes))
	seasonIDs := make([]string, 0, len(episodes))
	for i := range episodes {
		seriesIDs = append(seriesIDs, episodes[i].SeriesID)
		if episodes[i].SeasonID != nil {
			seasonIDs = append(seasonIDs, *episodes[i].SeasonID)
		}
	}

	// ② まとめて1回ずつ聞く
	series, err := u.db.Series.BatchGet(ctx, seriesIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	seasons, err := u.db.Season.BatchGet(ctx, seasonIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	//--------------------------------------------

	episodeIDs := episodes.IDs()
	ads, err := u.external.ListAds(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	views, err := u.external.ListViews(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	recs, err := u.external.ListRecommendations(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	external.MergeIntoEpisodes(episodes, ads, views, recs)

	_ = u.external.SendViewEvents(ctx, episodeIDs)

	resp := &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	return resp, nil
}
