package contract

import (
	matchmakingv1 "github.com/lisboon/lexy/gen/lexy/matchmaking/v1"
	"github.com/lisboon/lexy/internal/matchmaking/application"
)

func NewMatch(match application.Match) *matchmakingv1.Match {
	if match.ID == "" {
		return nil
	}
	teams := make([]*matchmakingv1.Team, len(match.Teams))
	for i, players := range match.Teams {
		teams[i] = &matchmakingv1.Team{}
		for _, player := range players {
			teams[i].PlayerIds = append(teams[i].PlayerIds, string(player))
		}
	}
	return &matchmakingv1.Match{
		MatchId: string(match.ID), Region: string(match.Region), Address: match.Address, Port: match.Port, Teams: teams,
	}
}
