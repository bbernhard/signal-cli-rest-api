package client

import (
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"os"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	uuid "github.com/gofrs/uuid"
)

type AttachmentEntry struct {
	MimeInfo         string
	FileName         string
	DirName          string
	Base64           string
	FilePath         string
	attachmentTmpDir string
}

func NewAttachmentEntry(attachmentData string, attachmentTmpDir string) (*AttachmentEntry, error) {
	attachmentEntry := AttachmentEntry{
		MimeInfo:         "",
		FileName:         "",
		DirName:          "",
		Base64:           "",
		FilePath:         "",
		attachmentTmpDir: attachmentTmpDir,
	}

	if err := attachmentEntry.extractMetaData(attachmentData); err != nil {
		return nil, err
	}

	return &attachmentEntry, nil
}

func (attachmentEntry *AttachmentEntry) extractMetaData(attachmentData string) error {
	base64FlagIndex := strings.LastIndex(attachmentData, "base64,")

	if !strings.Contains(attachmentData, "data:") || base64FlagIndex == -1 {
		attachmentEntry.Base64 = attachmentData
		return nil
	}

	attachmentEntry.Base64 = attachmentData[base64FlagIndex+len("base64,"):]
	if base64FlagIndex == 0 {
		return nil
	}

	mimeInfo, params, err := mime.ParseMediaType(strings.TrimPrefix(attachmentData[:base64FlagIndex-1], "data:"))
	if err != nil {
		return fmt.Errorf("Invalid attachment metadata: %w", err)
	}
	attachmentEntry.MimeInfo = mimeInfo
	attachmentEntry.FileName = params["filename"]
	return nil
}

func (attachmentEntry *AttachmentEntry) storeBase64AsTemporaryFile() error {
	if strings.Compare(attachmentEntry.Base64, "") == 0 {
		return errors.New("The base64 data does not exist.")
	}

	dec, err := base64.StdEncoding.DecodeString(attachmentEntry.Base64)
	if err != nil {
		return err
	}

	// if no custom filename
	if strings.Compare(attachmentEntry.FileName, "") == 0 {
		mimeType := mimetype.Detect(dec)

		fileNameUuid, err := uuid.NewV4()
		if err != nil {
			return err
		}
		attachmentEntry.FileName = fileNameUuid.String() + mimeType.Extension()
	}

	// The filename comes from the caller and is joined to a directory below,
	// and cleanUp removes the result, so it must name one entry in that directory.
	name := attachmentEntry.FileName
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return errors.New("The attachment filename must be a single file name.")
	}

	dirNameUuid, err := uuid.NewV4()
	if err != nil {
		return err
	}

	attachmentEntry.DirName = dirNameUuid.String()
	dirPath := attachmentEntry.attachmentTmpDir + attachmentEntry.DirName
	if err := os.Mkdir(dirPath, os.ModePerm); err != nil {
		return err
	}

	attachmentEntry.FilePath = dirPath + string(os.PathSeparator) + attachmentEntry.FileName

	f, err := os.Create(attachmentEntry.FilePath)
	if err != nil {
		attachmentEntry.cleanUp()
		return err
	}
	defer f.Close()

	if _, err := f.Write(dec); err != nil {
		attachmentEntry.cleanUp()
		return err
	}
	if err := f.Sync(); err != nil {
		attachmentEntry.cleanUp()
		return err
	}
	f.Close()

	return nil
}

func (attachmentEntry *AttachmentEntry) cleanUp() {
	if strings.Compare(attachmentEntry.FilePath, "") != 0 {
		os.Remove(attachmentEntry.FilePath)
	}

	if strings.Compare(attachmentEntry.DirName, "") != 0 {
		dirPath := attachmentEntry.attachmentTmpDir + attachmentEntry.DirName
		os.Remove(dirPath)
	}
}

func (attachmentEntry *AttachmentEntry) isWithMetaData() bool {
	return len(attachmentEntry.MimeInfo) > 0 && len(attachmentEntry.Base64) > 0
}

// isAudio prefers the mime type from the data URI. Attachments sent as plain
// base64 don't have one, so those are detected from the stored file instead.
func (attachmentEntry *AttachmentEntry) isAudio() bool {
	mimeInfo := attachmentEntry.MimeInfo
	if len(mimeInfo) == 0 && len(attachmentEntry.FilePath) > 0 {
		detected, err := mimetype.DetectFile(attachmentEntry.FilePath)
		if err != nil {
			return false
		}
		mimeInfo = detected.String()
	}

	return strings.HasPrefix(strings.ToLower(mimeInfo), "audio/")
}

// isVoiceNote reports whether the attachments should be sent as a voice note.
// signal-cli's voice note flag applies to every attachment of a message, so
// it's only set for a message with a single audio attachment.
func isVoiceNote(attachmentEntries []AttachmentEntry) bool {
	return len(attachmentEntries) == 1 && attachmentEntries[0].isAudio()
}

func (attachmentEntry *AttachmentEntry) toDataForSignal() string {
	if len(attachmentEntry.FilePath) > 0 {
		return attachmentEntry.FilePath
	}

	if !attachmentEntry.isWithMetaData() {
		return attachmentEntry.Base64
	}

	params := map[string]string{}
	if attachmentEntry.FileName != "" {
		params["filename"] = attachmentEntry.FileName
	}
	return "data:" + mime.FormatMediaType(attachmentEntry.MimeInfo, params) + ";base64," + attachmentEntry.Base64
}
