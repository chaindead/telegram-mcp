package media

import (
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the media module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_get_custom_emoji_packs", "Your installed custom emoji packs, featured packs, or packs matching a keyword."+kernel.UntrustedNote, kernel.TierRead, c.GetCustomEmojiPacks),
		kernel.NewTool(c.Client, "tg_get_custom_emoji_pack", "The emojis of one custom emoji (or sticker) pack, with document ids for use in messages."+kernel.UntrustedNote, kernel.TierRead, c.GetCustomEmojiPack),
		kernel.NewTool(c.Client, "tg_get_media_info", "What a message's media is: type, file name, size, dimensions, duration, link preview, poll, location or contact. Does not download."+kernel.UntrustedNote, kernel.TierRead, c.GetMediaInfo),
		kernel.NewTool(c.Client, "tg_inspect_document", "Read a message's image (returned as an image), PDF text or text file, up to 20 MB, without saving it."+kernel.UntrustedNote, kernel.TierRead, c.InspectDocument),
		kernel.NewTool(c.Client, "tg_list_photos", "List a chat's profile photos (avatars) or the photos posted in it, with ids for tg_open_photo. Read-only", kernel.TierRead, c.ListPhotos),
		kernel.NewTool(c.Client, "tg_open_photo", "Show one photo: an avatar by photo_id (default the current one) or a posted photo by message_id. Returned as an image; nothing is saved. Read-only", kernel.TierRead, c.OpenPhoto),
		kernel.NewTool(c.Client, "tg_get_photo_sheet", "Show up to 12 of a chat's avatars or posted photos as one labelled contact sheet image. Read-only", kernel.TierRead, c.GetPhotoSheet),
		kernel.NewTool(c.Client, "tg_view_video", "Look at a video, video note or GIF: up to 16 frames (evenly spaced over an optional start-end window) as images. Needs ffmpeg; no sound is transcribed. Read-only", kernel.TierRead, c.ViewVideo),
		kernel.NewTool(c.Client, "tg_preview_custom_emoji", "Show a custom emoji (its static picture) by document id. Read-only", kernel.TierRead, c.PreviewCustomEmoji),
		kernel.NewTool(c.Client, "tg_get_sticker_sets", "Your installed sticker packs.", kernel.TierRead, c.GetStickerSets),
		kernel.NewTool(c.Client, "tg_get_gif_search", "Find GIFs in your own chats by the text sent with them."+kernel.UntrustedNote, kernel.TierRead, c.GetGifSearch),
		kernel.NewTool(c.Client, "tg_download_media", "Save a message's photo or file into the download folder. First call (no confirm) returns size and estimated time for the user to approve; confirm=true starts a background download (job_id). Size capped by TG_DOWNLOAD_MAX_MB; refused for chats that forbid saving", kernel.TierWrite, c.DownloadMedia),
		kernel.NewTool(c.Client, "tg_download_status", "Progress of downloads started with tg_download_media: downloaded bytes, percent, speed, time left, and the file path and sha256 when done.", kernel.TierRead, c.DownloadStatus),
		kernel.NewTool(c.Client, "tg_list_upload_files", "List the files in the upload folder, the only place the send tools take files from. Local only", kernel.TierRead, c.ListUploadFiles),
		kernel.NewTool(c.Client, "tg_cancel_download", "Stop a running download; the partial file is deleted.", kernel.TierWrite, c.CancelDownload),
	)

	if c.SendPolicy.Enabled {

		limit := fmt.Sprintf(" Shares the send policy and the %d per hour limit with tg_send_message", c.SendPolicy.MaxPerHour)
		tools = append(tools,
			kernel.NewTool(c.Client, "tg_send_file", "Send a file from the upload folder: jpg/png as a photo, videos and audio playable, anything else as a file (as_document keeps photos uncompressed). Really sends."+limit, kernel.TierWrite, c.SendFile),
			kernel.NewTool(c.Client, "tg_send_album", "Send 2 to 10 files from the upload folder as one album. Really sends."+limit, kernel.TierWrite, c.SendAlbum),
			kernel.NewTool(c.Client, "tg_send_voice", "Send an .ogg (Opus) file from the upload folder as a voice message. Really sends."+limit, kernel.TierWrite, c.SendVoice),
			kernel.NewTool(c.Client, "tg_send_gif", "Send a .gif or silent .mp4 from the upload folder as an animation. Really sends."+limit, kernel.TierWrite, c.SendGIF),
			kernel.NewTool(c.Client, "tg_send_sticker", "Send a sticker from an installed set (by emoji or index) or a .webp file from the upload folder. Really sends."+limit, kernel.TierWrite, c.SendSticker),
			kernel.NewTool(c.Client, "tg_edit_message_media", "Replace the photo or file of your own message with a file from the upload folder. Others see the edit."+limit, kernel.TierWrite, c.EditMessageMedia),
		)
	}
	return tools
}
