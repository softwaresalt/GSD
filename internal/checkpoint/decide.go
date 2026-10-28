package checkpoint

// RED-phase structural stub (172.008-T). The real implementation lands with
// 172.005-T; every stub body panics with its own marker.

// ValidateCheckpointPayload is THE single decision procedure over a decoded
// payload. It is total: every input returns an Outcome.
func ValidateCheckpointPayload(payload any, origin Origin) Outcome {
	panic("not implemented:ValidateCheckpointPayload")
}

// ClassifyBytes parses raw bytes (unparseable and duplicate-key documents are
// CHECKPOINT_RECORD_MALFORMED) and then applies ValidateCheckpointPayload.
func ClassifyBytes(data []byte, origin Origin) Outcome {
	panic("not implemented:ClassifyBytes")
}
