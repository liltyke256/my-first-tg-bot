package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LaneStats struct {
	LightRunning int `json:"light_running"`
	LightQueued  int `json:"light_queued"`
	LightMax     int `json:"light_max"`
	HeavyRunning int `json:"heavy_running"`
	HeavyQueued  int `json:"heavy_queued"`
	HeavyMax     int `json:"heavy_max"`
}

type HealthResponse struct {
	OK      bool      `json:"ok"`
	FFmpeg  string    `json:"ffmpeg"`
	Version string    `json:"version"`
	Lanes   LaneStats `json:"lanes"`
	Auth    bool      `json:"auth"`
}

type JobOptions struct {
	Format     string
	VideoCodec string
	CRF        int
	Bitrate    string
	Scale      int
	Subs       string
	AudioOnly  bool
	LowRAM     bool

	InputPath string
	InputName string
	SubPath   string
	SubName   string
}

type SubmitResponse struct {
	ID      string   `json:"id"`
	Lane    string   `json:"lane"`
	Experts []string `json:"experts"`
}

type JobStatusResponse struct {
	ID          string   `json:"id"`
	Status      string   `json:"status"`
	Lane        string   `json:"lane"`
	QueuePos    int      `json:"queue_pos"`
	Experts     []string `json:"experts"`
	Error       string   `json:"error"`
	OutputBytes int64    `json:"output_bytes"`
	MaxRSSMB    float64  `json:"maxrss_mb"`
	DurationS   float64  `json:"duration_s"`
}

type WorkerClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewWorkerClient(baseURL, apiToken string) *WorkerClient {
	return &WorkerClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   strings.TrimSpace(apiToken),
		client:  &http.Client{Timeout: 10 * time.Minute},
	}
}

func (w *WorkerClient) setAuth(req *http.Request) {
	if w.token != "" {
		req.Header.Set("Authorization", "Bearer "+w.token)
	}
}

func (w *WorkerClient) Health(ctx context.Context) (*HealthResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.baseURL+"/health", nil)
	if err != nil {
		return nil, err
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("worker health HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var h HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return nil, err
	}
	return &h, nil
}

func (w *WorkerClient) SubmitJob(ctx context.Context, opts JobOptions) (*SubmitResponse, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)

	go func() {
		defer pw.Close()
		writeField := func(k, v string) error {
			return mw.WriteField(k, v)
		}
		if err := writeField("format", opts.Format); err != nil {
			pw.CloseWithError(err)
			return
		}
		if err := writeField("low_ram", strconv.FormatBool(opts.LowRAM)); err != nil {
			pw.CloseWithError(err)
			return
		}
		if err := writeField("audio_only", strconv.FormatBool(opts.AudioOnly)); err != nil {
			pw.CloseWithError(err)
			return
		}
		if opts.VideoCodec != "" && !opts.AudioOnly {
			if err := writeField("vcodec", opts.VideoCodec); err != nil {
				pw.CloseWithError(err)
				return
			}
		}
		if opts.CRF > 0 && !opts.AudioOnly {
			if err := writeField("crf", strconv.Itoa(opts.CRF)); err != nil {
				pw.CloseWithError(err)
				return
			}
		}
		if opts.Bitrate != "" {
			if err := writeField("bitrate", opts.Bitrate); err != nil {
				pw.CloseWithError(err)
				return
			}
		}
		if opts.Scale > 0 && !opts.AudioOnly {
			if err := writeField("scale", strconv.Itoa(opts.Scale)); err != nil {
				pw.CloseWithError(err)
				return
			}
		}
		if opts.Subs != "" && opts.Subs != "none" && !opts.AudioOnly {
			if err := writeField("subs", opts.Subs); err != nil {
				pw.CloseWithError(err)
				return
			}
		}

		inName := opts.InputName
		if inName == "" {
			inName = filepath.Base(opts.InputPath)
		}
		if err := copyFileToForm(mw, "input", inName, opts.InputPath); err != nil {
			pw.CloseWithError(err)
			return
		}

		if (opts.Subs == "soft" || opts.Subs == "burn") && opts.SubPath != "" && !opts.AudioOnly {
			subName := opts.SubName
			if subName == "" {
				subName = filepath.Base(opts.SubPath)
			}
			if err := copyFileToForm(mw, "subfile", subName, opts.SubPath); err != nil {
				pw.CloseWithError(err)
				return
			}
		}

		if err := mw.Close(); err != nil {
			pw.CloseWithError(err)
			return
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.baseURL+"/jobs", pr)
	if err != nil {
		pr.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w.setAuth(req)

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("submit job HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var sr SubmitResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, err
	}
	return &sr, nil
}

func copyFileToForm(mw *multipart.Writer, field, filename, path string) error {
	part, err := mw.CreateFormFile(field, filename)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(part, f)
	return err
}

func (w *WorkerClient) GetJob(ctx context.Context, jobID string) (*JobStatusResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.baseURL+"/jobs/"+jobID, nil)
	if err != nil {
		return nil, err
	}
	w.setAuth(req)

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("get job HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var st JobStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (w *WorkerClient) DownloadJob(ctx context.Context, jobID, dstPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.baseURL+"/jobs/"+jobID+"/download", nil)
	if err != nil {
		return err
	}
	w.setAuth(req)

	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("download job HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (w *WorkerClient) DeleteJob(ctx context.Context, jobID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, w.baseURL+"/jobs/"+jobID, nil)
	if err != nil {
		return err
	}
	w.setAuth(req)

	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return nil
}

func (w *WorkerClient) Process(
	ctx context.Context,
	opts JobOptions,
	outPath string,
	pollInterval time.Duration,
	onStatus func(JobStatusResponse),
) (*JobStatusResponse, error) {
	sub, err := w.SubmitJob(ctx, opts)
	if err != nil {
		return nil, err
	}
	jobID := sub.ID
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = w.DeleteJob(cleanCtx, jobID)
	}()

	lastKey := ""
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		st, err := w.GetJob(ctx, jobID)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s:%d", st.Status, st.QueuePos)
		if onStatus != nil && key != lastKey {
			onStatus(*st)
			lastKey = key
		}
		switch st.Status {
		case "done":
			if err := w.DownloadJob(ctx, jobID, outPath); err != nil {
				return nil, err
			}
			return st, nil
		case "failed":
			return st, fmt.Errorf("worker job failed: %s", st.Error)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
