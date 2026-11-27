package auth

import (
	"encoding/json"
	"log/slog"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
