package events

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	matchmakingv1 "github.com/lisboon/lexy/gen/lexy/matchmaking/v1"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/contract"
)

func encode(event application.MatchEvent) ([]byte, error) {
	message := &matchmakingv1.MatchEvent{
		Match: contract.NewMatch(event.Match),
		Queue: string(event.Queue),
		Time:  timestamppb.New(event.Time),
	}
	if event.Result != "" {
		message.Result = &structpb.Struct{}
		if err := protojson.Unmarshal([]byte(event.Result), message.Result); err != nil {
			return nil, fmt.Errorf("read the result: %w", err)
		}
	}
	return protojson.Marshal(message)
}
