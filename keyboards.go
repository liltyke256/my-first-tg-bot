package main

import (
	"fmt"
	"html"
	"strings"
)

func buildSettingsText(s *Session) string {
	o := s.Opts
	var b strings.Builder
	fmt.Fprintf(&b, "<b>🎬 VideoTool Menu</b>\n")
	fmt.Fprintf(&b, "File: <code>%s</code> (%s)\n\n", html.EscapeString(s.InputName), humanBytes(s.InputSize))

	if o.AudioOnly {
		fmt.Fprintf(&b, "Mode: <b>Audio Only</b>\n")
		fmt.Fprintf(&b, "Format: <b>%s</b>\n", strings.ToUpper(o.Format))
		if o.Bitrate != "" {
			fmt.Fprintf(&b, "Audio Bitrate: <b>%s</b>\n", o.Bitrate)
		} else {
			fmt.Fprintf(&b, "Audio Bitrate: <b>Auto</b>\n")
		}
	} else {
		fmt.Fprintf(&b, "Format: <b>%s</b>\n", strings.ToUpper(o.Format))
		codec := "Auto (copy if compatible)"
		if o.VideoCodec != "" {
			codec = strings.ToUpper(o.VideoCodec)
		}
		fmt.Fprintf(&b, "Codec: <b>%s</b>\n", codec)

		crf := "Off"
		if o.CRF > 0 {
			crf = fmt.Sprintf("CRF %d", o.CRF)
		}
		fmt.Fprintf(&b, "Compress: <b>%s</b>\n", crf)

		br := "Auto"
		if o.Bitrate != "" {
			br = o.Bitrate
		}
		fmt.Fprintf(&b, "Max Bitrate: <b>%s</b>\n", br)

		scale := "Original"
		if o.Scale > 0 {
			scale = fmt.Sprintf("%dp", o.Scale)
		}
		fmt.Fprintf(&b, "Scale: <b>%s</b>\n", scale)

		subs := "None"
		if o.Subs == "soft" || o.Subs == "burn" {
			label := "Soft Mux"
			if o.Subs == "burn" {
				label = "Burn In"
			}
			if s.SubName != "" {
				subs = fmt.Sprintf("%s (%s)", label, html.EscapeString(s.SubName))
			} else {
				subs = label + " (awaiting subtitle file)"
			}
		}
		fmt.Fprintf(&b, "Subtitles: <b>%s</b>\n", subs)

		lowRAM := "ON"
		if !o.LowRAM {
			lowRAM = "OFF"
		}
		fmt.Fprintf(&b, "Low-RAM: <b>%s</b>\n", lowRAM)
	}

	b.WriteString("\nPick a tool below, then tap <b>Process</b>.")
	return b.String()
}

func buildMainMenu(s *Session) *InlineKeyboardMarkup {
	o := s.Opts
	fmtLabel := fmt.Sprintf("📦 Format: %s", strings.ToUpper(o.Format))
	lowRAMLabel := "🧠 Low-RAM: ON"
	if !o.LowRAM {
		lowRAMLabel = "🧠 Low-RAM: OFF"
	}

	if o.AudioOnly {
		return &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{
					{Text: "🎵 Audio Format", CallbackData: "menu:audio"},
					{Text: "📊 Bitrate", CallbackData: "menu:abitrate"},
				},
				{
					{Text: "🎬 Switch to Video", CallbackData: "action:video_mode"},
				},
				{
					{Text: "▶️ Process", CallbackData: "action:run"},
					{Text: "✖️ Cancel", CallbackData: "action:cancel"},
				},
			},
		}
	}

	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: fmtLabel, CallbackData: "menu:format"},
				{Text: "🗜 Compress (CRF)", CallbackData: "menu:crf"},
			},
			{
				{Text: "📐 Resize", CallbackData: "menu:scale"},
				{Text: "🎞 Codec", CallbackData: "menu:codec"},
			},
			{
				{Text: "📊 Max Bitrate", CallbackData: "menu:bitrate"},
				{Text: "💬 Subtitles", CallbackData: "menu:subs"},
			},
			{
				{Text: "🎵 Extract Audio", CallbackData: "menu:audio"},
				{Text: lowRAMLabel, CallbackData: "toggle:lowram"},
			},
			{
				{Text: "▶️ Process", CallbackData: "action:run"},
				{Text: "✖️ Cancel", CallbackData: "action:cancel"},
			},
		},
	}
}

func buildFormatMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "MP4", CallbackData: "set:format:mp4"},
				{Text: "MKV", CallbackData: "set:format:mkv"},
			},
			{
				{Text: "WEBM", CallbackData: "set:format:webm"},
				{Text: "MOV", CallbackData: "set:format:mov"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildCRFMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Off (0)", CallbackData: "set:crf:0"},
				{Text: "Light (23)", CallbackData: "set:crf:23"},
			},
			{
				{Text: "Balanced (28)", CallbackData: "set:crf:28"},
				{Text: "Small (32)", CallbackData: "set:crf:32"},
			},
			{
				{Text: "Tiny (36)", CallbackData: "set:crf:36"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildScaleMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Original", CallbackData: "set:scale:0"},
				{Text: "1080p", CallbackData: "set:scale:1080"},
			},
			{
				{Text: "720p", CallbackData: "set:scale:720"},
				{Text: "480p", CallbackData: "set:scale:480"},
			},
			{
				{Text: "360p", CallbackData: "set:scale:360"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildCodecMenu(format string) *InlineKeyboardMarkup {
	if format == "webm" {
		return &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{
					{Text: "Auto (VP9/copy)", CallbackData: "set:codec:"},
					{Text: "VP9", CallbackData: "set:codec:vp9"},
				},
				{
					{Text: "⬅️ Back", CallbackData: "menu:main"},
				},
			},
		}
	}
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Auto (copy if ok)", CallbackData: "set:codec:"},
				{Text: "H.264", CallbackData: "set:codec:h264"},
			},
			{
				{Text: "x265 / HEVC", CallbackData: "set:codec:x265"},
				{Text: "VP9", CallbackData: "set:codec:vp9"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildBitrateMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Auto", CallbackData: "set:bitrate:"},
				{Text: "2M", CallbackData: "set:bitrate:2M"},
			},
			{
				{Text: "1M", CallbackData: "set:bitrate:1M"},
				{Text: "500k", CallbackData: "set:bitrate:500k"},
			},
			{
				{Text: "250k", CallbackData: "set:bitrate:250k"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildAudioBitrateMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Auto", CallbackData: "set:bitrate:"},
				{Text: "128k", CallbackData: "set:bitrate:128k"},
			},
			{
				{Text: "192k", CallbackData: "set:bitrate:192k"},
				{Text: "320k", CallbackData: "set:bitrate:320k"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildSubsMenu(hasSub bool) *InlineKeyboardMarkup {
	rows := [][]InlineKeyboardButton{
		{
			{Text: "None", CallbackData: "set:subs:none"},
		},
		{
			{Text: "Soft Mux (fast)", CallbackData: "set:subs:soft"},
			{Text: "Burn In (re-encode)", CallbackData: "set:subs:burn"},
		},
	}
	if hasSub {
		rows = append(rows, []InlineKeyboardButton{
			{Text: "🗑 Remove Subtitle File", CallbackData: "action:clear_sub"},
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "⬅️ Back", CallbackData: "menu:main"},
	})
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}

func buildAudioMenu() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "MP3", CallbackData: "set:audio:mp3"},
				{Text: "AAC", CallbackData: "set:audio:aac"},
				{Text: "M4A", CallbackData: "set:audio:m4a"},
			},
			{
				{Text: "OPUS", CallbackData: "set:audio:opus"},
				{Text: "OGG", CallbackData: "set:audio:ogg"},
			},
			{
				{Text: "FLAC", CallbackData: "set:audio:flac"},
				{Text: "WAV", CallbackData: "set:audio:wav"},
			},
			{
				{Text: "⬅️ Back", CallbackData: "menu:main"},
			},
		},
	}
}

func buildProcessingKeyboard() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "🛑 Cancel Job", CallbackData: "action:cancel_job"},
			},
		},
	}
}

func buildStartKeyboard() *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "📡 Worker Status", CallbackData: "action:status"},
			},
		},
	}
}
