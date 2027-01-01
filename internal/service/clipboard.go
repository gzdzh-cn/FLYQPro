package service

import (
	"encoding/base64"
	"errors"
	"strings"

	"flyqpro/internal/chat"
	"flyqpro/internal/platform/clip"
)

type ClipboardService struct{ chat *ChatService }

func NewClipboardService(s *ChatService) *ClipboardService { return &ClipboardService{chat: s} }
func (s *ClipboardService) WriteText(text string) error {
	if text == "" || strings.ContainsRune(text, 0) {
		return errors.New("无法复制空文本或包含空字符的文本")
	}
	return clip.WriteText(text)
}
func (s *ClipboardService) CopyImage(id string) error {
	attachment, _, err := s.chat.attachmentFile(id)
	if err != nil {
		return err
	}
	data, err := clip.File(attachment.LocalPath)
	if err != nil {
		return err
	}
	return writeClipboardImage(data)
}

// CopySharedImage resolves the original through the same access checks as preview.
// The WebView cannot supply an arbitrary local filesystem path.
func (s *ClipboardService) CopySharedImage(deviceID, folderID, relativePath string) error {
	if deviceID == "" {
		folder, err := localSharedFolder(folderID)
		if err != nil {
			return err
		}
		_, path, err := chat.GetSharedEntry(folder.RootPath, relativePath, false)
		if err != nil {
			return err
		}
		data, err := clip.File(path)
		if err != nil {
			return err
		}
		return writeClipboardImage(data)
	}
	preview, err := s.chat.GetFriendSharedEntryPreview(deviceID, folderID, relativePath)
	if err != nil {
		return err
	}
	header, encoded, ok := strings.Cut(preview, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
		return errors.New("无法读取共享图片原图")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return err
	}
	return writeClipboardImage(data)
}

func writeClipboardImage(data []byte) error {
	im, format, err := clip.Decode(data)
	if err != nil {
		return err
	}
	if format != "png" {
		data, err = clip.PNG(im)
		if err != nil {
			return err
		}
	}
	return clip.Write(data)
}

func (s *ClipboardService) ReadImages() ([]string, error) {
	paths, data, err := clip.Read()
	if err != nil {
		return nil, err
	}
	result := []string{}
	total := 0
	add := func(b []byte) error {
		im, kind, err := clip.Decode(b)
		if err != nil {
			return err
		}
		if kind == "bmp" {
			b, err = clip.PNG(im)
			if err != nil {
				return err
			}
			kind = "png"
		}
		total += len(b)
		if total > clip.MaxBytes*2 {
			return errors.New("图片总大小超过 200 MiB，请分批粘贴")
		}
		result = append(result, "data:image/"+kind+";base64,"+base64.StdEncoding.EncodeToString(b))
		return nil
	}
	if len(data) > 0 {
		if err := add(data); err != nil {
			return nil, err
		}
	}
	for _, path := range paths {
		if !isClipboardImage(path) {
			continue
		}
		b, err := clip.File(path)
		if err != nil {
			return nil, err
		}
		if err := add(b); err != nil {
			return nil, err
		}
	}
	return result, nil
}
func isClipboardImage(path string) bool {
	for _, s := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp"} {
		if strings.HasSuffix(strings.ToLower(path), s) {
			return true
		}
	}
	return false
}
