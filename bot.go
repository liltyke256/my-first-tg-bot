package main

import (
	"context"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Session struct {
	ChatID       int64
	SourceMsgID  int64
	MenuMsgID    int64
	Dir          string
	InputName    string
	InputSize    int64
	SubName      string
	AwaitingSub  bool
	Opts         JobOptions
	UpdatedAt    time.Time
}

type Bot struct {
	baseCtx     context.Context
	tg          *TelegramClient
	worker      *WorkerClient
	dataDir     string
	maxFileSize int64

	mu         sync.Mutex
	sessions   map[int64]*Session
	activeJobs map[int64]context.CancelFunc
}

func NewBot(baseCtx context.Context, tg *TelegramClient, worker *WorkerClient, dataDir string, maxFileMB int) *Bot {
	return &Bot{
		baseCtx:     baseCtx,
		tg:          tg,
		worker:      worker,
		dataDir:     dataDir,
		maxFileSize: int64(maxFileMB) << 20,
		sessions:    make(map[int64]*Session),
		activeJobs:  make(map[int64]context.CancelFunc),
	}
}

func (b *Bot) HandleUpdate(u Update) {
	if u.CallbackQuery != nil {
		b.handleCallback(u.CallbackQuery)
		return
	}
	if u.Message != nil {
		b.handleMessage(u.Message)
	}
}

func (b *Bot) handleMessage(msg *Message) {
	chatID := msg.Chat.ID
	text := strings.TrimSpace(msg.Text)

	if strings.HasPrefix(text, "/") {
		cmd := strings.Fields(text)[0]
		cmd = strings.Split(cmd, "@")[0]
		switch cmd {
		case "/start", "/help":
			welcome := "<b>👋 VideoTool Bot</b>\n\nSend me any video (or video/audio file) to open the inline tool menu:\n" +
				"• Convert / remux (MP4, MKV, WEBM, MOV)\n" +
				"• Compress (CRF) &amp; Max Bitrate\n" +
				"• Resize (1080p, 720p, 480p, 360p)\n" +
				"• Video Codec (H.264, x265/HEVC, VP9)\n" +
				"• Subtitles (Soft Mux or Burn In)\n" +
				"• Extract Audio (MP3, AAC, M4A, OPUS, OGG, FLAC, WAV)\n" +
				"• Low-RAM toggle\n\n" +
				"Commands: /status · /cancel"
			_, _ = b.tg.SendMessage(b.baseCtx, chatID, welcome, 0, buildStartKeyboard())
		case "/status":
			b.sendWorkerStatus(chatID, msg.MessageID)
		case "/cancel":
			b.cancelAllForChat(chatID, true)
		}
		return
	}

	var fileID, fileName string
	var fileSize int64
	switch {
	case msg.Video != nil:
		fileID = msg.Video.FileID
		fileName = msg.Video.FileName
		fileSize = msg.Video.FileSize
		if fileName == "" {
			fileName = "video.mp4"
		}
	case msg.Document != nil:
		fileID = msg.Document.FileID
		fileName = msg.Document.FileName
		fileSize = msg.Document.FileSize
		if fileName == "" {
			fileName = "file.bin"
		}
	case msg.Audio != nil:
		fileID = msg.Audio.FileID
		fileName = msg.Audio.FileName
		fileSize = msg.Audio.FileSize
		if fileName == "" {
			fileName = "audio.mp3"
		}
	default:
		return
	}

	if b.maxFileSize > 0 && fileSize > b.maxFileSize {
		_, _ = b.tg.SendMessage(b.baseCtx, chatID,
			fmt.Sprintf("File is too large (%s). Current limit is %s.", humanBytes(fileSize), humanBytes(b.maxFileSize)),
			msg.MessageID, nil)
		return
	}

	// Check if user is uploading a subtitle file for the current session.
	ext := strings.ToLower(filepath.Ext(fileName))
	if isSubtitleExt(ext) {
		b.mu.Lock()
		s, ok := b.sessions[chatID]
		b.mu.Unlock()
		if ok && s.AwaitingSub {
			b.attachSubtitle(s, fileID, fileName, msg.MessageID)
			return
		}
	}

	b.startNewSession(chatID, msg.MessageID, fileID, fileName, fileSize)
}

func (b *Bot) attachSubtitle(s *Session, fileID, fileName string, msgID int64) {
	tgFile, err := b.tg.GetFile(b.baseCtx, fileID)
	if err != nil {
		_, _ = b.tg.SendMessage(b.baseCtx, s.ChatID, "Failed to read subtitle from Telegram: "+html.EscapeString(err.Error()), msgID, nil)
		return
	}
	subPath := filepath.Join(s.Dir, "sub"+strings.ToLower(filepath.Ext(fileName)))
	if err := b.tg.DownloadFileToPath(b.baseCtx, tgFile.FilePath, subPath); err != nil {
		_, _ = b.tg.SendMessage(b.baseCtx, s.ChatID, "Failed to download subtitle: "+html.EscapeString(err.Error()), msgID, nil)
		return
	}

	b.mu.Lock()
	s.SubName = fileName
	s.Opts.SubPath = subPath
	s.Opts.SubName = fileName
	s.AwaitingSub = false
	s.UpdatedAt = time.Now()
	b.mu.Unlock()

	_, _ = b.tg.SendMessage(b.baseCtx, s.ChatID,
		fmt.Sprintf("✅ Attached subtitle: <code>%s</code>", html.EscapeString(fileName)),
		msgID, nil)
	if s.MenuMsgID > 0 {
		_ = b.tg.EditMessageText(b.baseCtx, s.ChatID, s.MenuMsgID, buildSettingsText(s), buildMainMenu(s))
	}
}

func (b *Bot) startNewSession(chatID, srcMsgID int64, fileID, fileName string, fileSize int64) {
	b.mu.Lock()
	if _, busy := b.activeJobs[chatID]; busy {
		b.mu.Unlock()
		_, _ = b.tg.SendMessage(b.baseCtx, chatID, "You already have a job running. Tap Cancel Job or send /cancel first.", srcMsgID, nil)
		return
	}
	if old, ok := b.sessions[chatID]; ok && old.Dir != "" {
		os.RemoveAll(old.Dir)
	}
	b.mu.Unlock()

	statusMsg, err := b.tg.SendMessage(b.baseCtx, chatID, "⏳ Downloading file from Telegram…", srcMsgID, nil)
	if err != nil {
		log.Printf("send status msg error: %v", err)
		return
	}

	tgFile, err := b.tg.GetFile(b.baseCtx, fileID)
	if err != nil {
		_ = b.tg.EditMessageText(b.baseCtx, chatID, statusMsg.MessageID,
			"❌ Could not fetch file: "+html.EscapeString(err.Error()), nil)
		return
	}

	dir, err := os.MkdirTemp(b.dataDir, "tgjob-*")
	if err != nil {
		_ = b.tg.EditMessageText(b.baseCtx, chatID, statusMsg.MessageID,
			"❌ Temp storage error: "+html.EscapeString(err.Error()), nil)
		return
	}

	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == "" || len(ext) > 8 {
		ext = strings.ToLower(filepath.Ext(tgFile.FilePath))
	}
	if ext == "" {
		ext = ".mp4"
	}
	inPath := filepath.Join(dir, "input"+ext)

	if err := b.tg.DownloadFileToPath(b.baseCtx, tgFile.FilePath, inPath); err != nil {
		os.RemoveAll(dir)
		_ = b.tg.EditMessageText(b.baseCtx, chatID, statusMsg.MessageID,
			"❌ Download failed: "+html.EscapeString(err.Error()), nil)
		return
	}

	if fileSize == 0 {
		if st, err := os.Stat(inPath); err == nil {
			fileSize = st.Size()
		}
	}

	s := &Session{
		ChatID:      chatID,
		SourceMsgID: srcMsgID,
		MenuMsgID:   statusMsg.MessageID,
		Dir:         dir,
		InputName:   fileName,
		InputSize:   fileSize,
		Opts: JobOptions{
			Format:    "mp4",
			Subs:      "none",
			LowRAM:    true,
			InputPath: inPath,
			InputName: fileName,
		},
		UpdatedAt: time.Now(),
	}

	b.mu.Lock()
	b.sessions[chatID] = s
	b.mu.Unlock()

	_ = b.tg.EditMessageText(b.baseCtx, chatID, statusMsg.MessageID, buildSettingsText(s), buildMainMenu(s))
}

func (b *Bot) handleCallback(cq *CallbackQuery) {
	if cq.Message == nil {
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "", false)
		return
	}
	chatID := cq.Message.Chat.ID
	msgID := cq.Message.MessageID
	data := cq.Data

	if data == "action:status" {
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Checking worker…", false)
		b.sendWorkerStatus(chatID, msgID)
		return
	}
	if data == "action:cancel_job" {
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Canceling job…", false)
		b.cancelAllForChat(chatID, false)
		_ = b.tg.EditMessageText(b.baseCtx, chatID, msgID, "🛑 Job canceled.", nil)
		return
	}

	b.mu.Lock()
	s, ok := b.sessions[chatID]
	b.mu.Unlock()
	if !ok {
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Session expired. Send a video again.", true)
		return
	}

	var toast string
	var text string
	var kb *InlineKeyboardMarkup

	switch {
	case data == "menu:main":
		text = buildSettingsText(s)
		kb = buildMainMenu(s)
	case data == "menu:format":
		text = "<b>📦 Choose Output Video Format</b>\nNote: WEBM only supports VP8/VP9/AV1."
		kb = buildFormatMenu()
	case data == "menu:crf":
		text = "<b>🗜 Choose Compression (CRF)</b>\nLower = better quality &amp; larger file. Higher = smaller file."
		kb = buildCRFMenu()
	case data == "menu:scale":
		text = "<b>📐 Choose Max Height (Scale)</b>\nOnly downscales if input is taller."
		kb = buildScaleMenu()
	case data == "menu:codec":
		text = "<b>🎞 Choose Video Codec</b>"
		kb = buildCodecMenu(s.Opts.Format)
	case data == "menu:bitrate":
		text = "<b>📊 Choose Max Video Bitrate</b>"
		kb = buildBitrateMenu()
	case data == "menu:abitrate":
		text = "<b>📊 Choose Audio Bitrate</b>"
		kb = buildAudioBitrateMenu()
	case data == "menu:subs":
		text = "<b>💬 Subtitle Mode</b>\n• <b>Soft Mux</b>: fast track embed (no video re-encode)\n• <b>Burn In</b>: permanent subtitles on video (re-encodes)"
		kb = buildSubsMenu(s.Opts.SubPath != "")
	case data == "menu:audio":
		text = "<b>🎵 Extract Audio Only</b>\nChoose target audio format:"
		kb = buildAudioMenu()

	case data == "toggle:lowram":
		b.mu.Lock()
		s.Opts.LowRAM = !s.Opts.LowRAM
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)
	case data == "action:video_mode":
		b.mu.Lock()
		s.Opts.AudioOnly = false
		s.Opts.Format = "mp4"
		s.Opts.Bitrate = ""
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)
	case data == "action:clear_sub":
		b.mu.Lock()
		if s.Opts.SubPath != "" {
			os.Remove(s.Opts.SubPath)
		}
		s.Opts.SubPath = ""
		s.Opts.SubName = ""
		s.SubName = ""
		s.Opts.Subs = "none"
		s.AwaitingSub = false
		b.mu.Unlock()
		toast = "Subtitle removed"
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:format:"):
		fmtVal := strings.TrimPrefix(data, "set:format:")
		b.mu.Lock()
		s.Opts.AudioOnly = false
		s.Opts.Format = fmtVal
		if fmtVal == "webm" && (s.Opts.VideoCodec == "h264" || s.Opts.VideoCodec == "x265") {
			s.Opts.VideoCodec = ""
			toast = "Cleared incompatible codec for WEBM"
		}
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:crf:"):
		v, _ := strconv.Atoi(strings.TrimPrefix(data, "set:crf:"))
		b.mu.Lock()
		s.Opts.CRF = v
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:scale:"):
		v, _ := strconv.Atoi(strings.TrimPrefix(data, "set:scale:"))
		b.mu.Lock()
		s.Opts.Scale = v
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:codec:"):
		v := strings.TrimPrefix(data, "set:codec:")
		b.mu.Lock()
		s.Opts.VideoCodec = v
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:bitrate:"):
		v := strings.TrimPrefix(data, "set:bitrate:")
		b.mu.Lock()
		s.Opts.Bitrate = v
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:audio:"):
		v := strings.TrimPrefix(data, "set:audio:")
		b.mu.Lock()
		s.Opts.AudioOnly = true
		s.Opts.Format = v
		s.Opts.VideoCodec = ""
		s.Opts.CRF = 0
		s.Opts.Scale = 0
		s.Opts.Subs = "none"
		s.AwaitingSub = false
		b.mu.Unlock()
		text = buildSettingsText(s)
		kb = buildMainMenu(s)

	case strings.HasPrefix(data, "set:subs:"):
		mode := strings.TrimPrefix(data, "set:subs:")
		b.mu.Lock()
		s.Opts.Subs = mode
		if mode == "none" {
			s.AwaitingSub = false
			b.mu.Unlock()
			text = buildSettingsText(s)
			kb = buildMainMenu(s)
		} else if s.Opts.SubPath == "" {
			s.AwaitingSub = true
			b.mu.Unlock()
			text = fmt.Sprintf("💬 Send your subtitle file (<code>.srt</code>, <code>.ass</code>, <code>.vtt</code>) now for <b>%s</b> mode, or tap Back.", strings.ToUpper(mode))
			kb = &InlineKeyboardMarkup{
				InlineKeyboard: [][]InlineKeyboardButton{
					{{Text: "⬅️ Back", CallbackData: "menu:main"}},
				},
			}
		} else {
			s.AwaitingSub = false
			b.mu.Unlock()
			text = buildSettingsText(s)
			kb = buildMainMenu(s)
		}

	case data == "action:cancel":
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Canceled", false)
		b.cancelAllForChat(chatID, false)
		_ = b.tg.EditMessageText(b.baseCtx, chatID, msgID, "✖️ Session cleared. Send another video anytime.", nil)
		return

	case data == "action:run":
		if (s.Opts.Subs == "soft" || s.Opts.Subs == "burn") && s.Opts.SubPath == "" && !s.Opts.AudioOnly {
			_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Please upload a subtitle file first (or set Subtitles to None).", true)
			return
		}
		_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, "Sending job to worker…", false)
		go b.runSessionJob(s, msgID)
		return
	}

	_ = b.tg.AnswerCallbackQuery(b.baseCtx, cq.ID, toast, false)
	if text != "" {
		_ = b.tg.EditMessageText(b.baseCtx, chatID, msgID, text, kb)
	}
}

func (b *Bot) runSessionJob(s *Session, menuMsgID int64) {
	chatID := s.ChatID
	jobCtx, cancel := context.WithCancel(b.baseCtx)

	b.mu.Lock()
	if _, busy := b.activeJobs[chatID]; busy {
		b.mu.Unlock()
		cancel()
		return
	}
	b.activeJobs[chatID] = cancel
	opts := s.Opts
	dir := s.Dir
	srcMsgID := s.SourceMsgID
	delete(b.sessions, chatID)
	b.mu.Unlock()

	defer func() {
		cancel()
		b.mu.Lock()
		delete(b.activeJobs, chatID)
		b.mu.Unlock()
		os.RemoveAll(dir)
	}()

	_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID,
		"📤 Uploading to videotool-worker…", buildProcessingKeyboard())

	outName := "output." + opts.Format
	outPath := filepath.Join(dir, outName)

	st, err := b.worker.Process(jobCtx, opts, outPath, 2*time.Second, func(st JobStatusResponse) {
		var line string
		switch st.Status {
		case "queued":
			line = fmt.Sprintf("⏳ Queued (#%d) in <b>%s</b> lane…\nExperts: <code>%s</code>",
				st.QueuePos, st.Lane, strings.Join(st.Experts, ", "))
		case "running":
			line = fmt.Sprintf("⚙️ Processing in <b>%s</b> lane…\nExperts: <code>%s</code>",
				st.Lane, strings.Join(st.Experts, ", "))
		default:
			return
		}
		_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID, line, buildProcessingKeyboard())
	})
	if err != nil {
		if jobCtx.Err() == context.Canceled {
			return
		}
		_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID,
			"❌ Failed: <code>"+html.EscapeString(err.Error())+"</code>", nil)
		return
	}

	_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID,
		"📥 Done on worker! Uploading result to Telegram…", nil)

	caption := fmt.Sprintf("✅ <b>%s</b> · %s · %.1fs · lane: <b>%s</b>\nExperts: <code>%s</code>",
		strings.ToUpper(opts.Format),
		humanBytes(st.OutputBytes),
		st.DurationS,
		st.Lane,
		strings.Join(st.Experts, ", "),
	)
	if st.MaxRSSMB > 0 {
		caption += fmt.Sprintf(" · RAM: %.0f MB", st.MaxRSSMB)
	}

	method, field := "sendDocument", "document"
	switch opts.Format {
	case "mp4", "mov":
		method, field = "sendVideo", "video"
	case "mp3", "m4a", "flac", "wav", "ogg", "opus", "aac":
		method, field = "sendAudio", "audio"
	}

	if err := b.tg.SendMedia(jobCtx, method, field, chatID, outPath, outName, caption, srcMsgID); err != nil {
		_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID,
			"❌ Failed to upload result to Telegram: <code>"+html.EscapeString(err.Error())+"</code>", nil)
		return
	}
	_ = b.tg.EditMessageText(b.baseCtx, chatID, menuMsgID, "✅ Sent!", nil)
}

func (b *Bot) sendWorkerStatus(chatID, replyToMsgID int64) {
	ctx, cancel := context.WithTimeout(b.baseCtx, 10*time.Second)
	defer cancel()
	h, err := b.worker.Health(ctx)
	if err != nil {
		_, _ = b.tg.SendMessage(b.baseCtx, chatID,
			"❌ Worker unreachable: <code>"+html.EscapeString(err.Error())+"</code>", replyToMsgID, nil)
		return
	}
	text := fmt.Sprintf("<b>📡 Worker Status</b>\nFFmpeg: <code>%s</code>\nLight lane: <b>%d/%d</b> running (%d queued)\nHeavy lane: <b>%d/%d</b> running (%d queued)\nAuth: <b>%v</b>",
		html.EscapeString(h.Version),
		h.Lanes.LightRunning, h.Lanes.LightMax, h.Lanes.LightQueued,
		h.Lanes.HeavyRunning, h.Lanes.HeavyMax, h.Lanes.HeavyQueued,
		h.Auth,
	)
	_, _ = b.tg.SendMessage(b.baseCtx, chatID, text, replyToMsgID, nil)
}

func (b *Bot) cancelAllForChat(chatID int64, notify bool) {
	b.mu.Lock()
	cancel, hasJob := b.activeJobs[chatID]
	s, hasSess := b.sessions[chatID]
	if hasSess {
		delete(b.sessions, chatID)
	}
	b.mu.Unlock()

	if hasJob {
		cancel()
	}
	if hasSess && s.Dir != "" {
		os.RemoveAll(s.Dir)
	}
	if notify {
		if hasJob || hasSess {
			_, _ = b.tg.SendMessage(b.baseCtx, chatID, "✖️ Canceled and cleaned up.", 0, nil)
		} else {
			_, _ = b.tg.SendMessage(b.baseCtx, chatID, "Nothing active to cancel.", 0, nil)
		}
	}
}

func isSubtitleExt(ext string) bool {
	switch ext {
	case ".srt", ".ass", ".ssa", ".vtt":
		return true
	default:
		return false
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
