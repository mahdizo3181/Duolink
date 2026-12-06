package serve

import "sync/atomic"

type Stats struct {
	ActiveStreams     atomic.Int64
	BusyRejections    atomic.Int64
	UpstreamErrors    atomic.Int64
	UploadBodyBytes   atomic.Int64
	DownloadBodyBytes atomic.Int64
}

func (s *Stats) Snapshot(role string) map[string]any {
	return map[string]any{
		"role":                role,
		"active_streams":      s.ActiveStreams.Load(),
		"busy_rejections":     s.BusyRejections.Load(),
		"upstream_errors":     s.UpstreamErrors.Load(),
		"upload_body_bytes":   s.UploadBodyBytes.Load(),
		"download_body_bytes": s.DownloadBodyBytes.Load(),
	}
}
