package client

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ds "github.com/bbernhard/signal-cli-rest-api/datastructs"
)

func Test_Attachment_ExtractMetadata_ShouldPrepareDataFor_toDataForSignal(t *testing.T) {
	testCases := []struct {
		nameTest             string
		inputData            string
		resultIsWithMetaData bool
		base64Expected       string
		base64Valid          bool
		fileNameExpected     string
		mimeInfoExpected     string
		toDataForSignal      string
	}{
		{
			"BC base64 - compatibility", "MTIzNDU=", false, "MTIzNDU=", true, "", "", "MTIzNDU=",
		},
		{
			"+base64 -data -filename", "base64,MTIzNDU=", false, "base64,MTIzNDU=", false, "", "", "base64,MTIzNDU=",
		},
		{
			"+base64 +data -filename", "data:someData;base64,MTIzNDU=", true, "MTIzNDU=", true, "", "somedata", "data:somedata;base64,MTIzNDU=",
		},
		{
			"+base64 -data +filename", "filename=file.name;base64,MTIzNDU=", false, "filename=file.name;base64,MTIzNDU=", false, "", "", "filename=file.name;base64,MTIzNDU=",
		},
		{
			"+base64 +data +filename", "data:someData;filename=file.name;base64,MTIzNDU=", true, "MTIzNDU=", true, "file.name", "somedata", "data:somedata; filename=file.name;base64,MTIzNDU=",
		},
		{
			"-base64 -data -filename", "INVALIDMTIzNDU=", false, "INVALIDMTIzNDU=", false, "", "", "INVALIDMTIzNDU=",
		},
		{
			"-base64 +data -filename", "data:someData;INVALIDMTIzNDU=", false, "data:someData;INVALIDMTIzNDU=", false, "", "", "data:someData;INVALIDMTIzNDU=",
		},
		{
			"-base64 -data +filename", "filename=file.name;INVALIDMTIzNDU=", false, "filename=file.name;INVALIDMTIzNDU=", false, "", "", "filename=file.name;INVALIDMTIzNDU=",
		},
		{
			"-base64 +data +filename", "data:someData;filename=file.name;INVALIDMTIzNDU=", false, "data:someData;filename=file.name;INVALIDMTIzNDU=", false, "", "", "data:someData;filename=file.name;INVALIDMTIzNDU=",
		},
		{
			"base64 prefix at start +data", "base64,data:someData", false, "data:someData", false, "", "", "data:someData",
		},
	}

	attachmentTmp := flag.String("attachment-tmp-dir", string(os.PathSeparator)+"tmp"+string(os.PathSeparator), "Attachment tmp directory")

	for _, tt := range testCases {
		t.Run(tt.nameTest, func(t *testing.T) {
			attachmentEntry, err := NewAttachmentEntry(tt.inputData, *attachmentTmp)
			if err != nil {
				t.Fatalf("NewAttachmentEntry: %v", err)
			}

			if attachmentEntry.isWithMetaData() != tt.resultIsWithMetaData {
				t.Errorf("isWithMetaData() got \"%v\", want \"%v\"", attachmentEntry.isWithMetaData(), tt.resultIsWithMetaData)
			}

			if strings.Compare(attachmentEntry.Base64, tt.base64Expected) != 0 {
				t.Errorf("Base64 got \"%v\", want \"%v\"", attachmentEntry.Base64, tt.base64Expected)
			}

			if strings.Compare(attachmentEntry.FileName, tt.fileNameExpected) != 0 {
				t.Errorf("FileName got \"%v\", want \"%v\"", attachmentEntry.FileName, tt.fileNameExpected)
			}

			if strings.Compare(attachmentEntry.MimeInfo, tt.mimeInfoExpected) != 0 {
				t.Errorf("MimeInfo got \"%v\", want \"%v\"", attachmentEntry.MimeInfo, tt.mimeInfoExpected)
			}

			if strings.Compare(attachmentEntry.toDataForSignal(), tt.toDataForSignal) != 0 {
				t.Errorf("toDataForSignal() got \"%v\", want \"%v\"", attachmentEntry.toDataForSignal(), tt.toDataForSignal)
			}

			err = attachmentEntry.storeBase64AsTemporaryFile()
			if err != nil && tt.base64Valid {
				t.Error("storeBase64AsTemporaryFile error: %w", err)
				return
			}

			info, err := os.Stat(attachmentEntry.FilePath)
			if os.IsNotExist(err) && tt.base64Valid {
				t.Error("file not exists after storeBase64AsTemporaryFile: %w", err)
				return
			}
			if (info == nil || info.IsDir()) && tt.base64Valid {
				t.Error("is not a file by path after storeBase64AsTemporaryFile")
				t.Error(attachmentEntry)
				return
			}

			attachmentEntry.cleanUp()

			info, err = os.Stat(attachmentEntry.FilePath)
			if info != nil && !os.IsNotExist(err) && tt.base64Valid {
				t.Error("no info or file exists after cleanUp")
				return
			}
			info, err = os.Stat(*attachmentTmp + attachmentEntry.DirName)
			if info != nil && !os.IsNotExist(err) && tt.base64Valid {
				t.Error("dir exists after cleanUp")
				return
			}
		})
	}
}

func Test_Attachment_ExtractMetadata_ParsesMimeParameters(t *testing.T) {
	testCases := []struct {
		nameTest         string
		inputData        string
		mimeInfoExpected string
		fileNameExpected string
	}{
		{"quoted filename", `data:text/plain;filename="my file.txt";base64,aGVsbG8=`, "text/plain", "my file.txt"},
		{"space before parameter", `data:text/plain; filename=file.txt;base64,aGVsbG8=`, "text/plain", "file.txt"},
		{"RFC 2231 filename", `data:text/plain;filename*=utf-8''r%C3%A4ksm%C3%B6rg%C3%A5s.txt;base64,aGVsbG8=`, "text/plain", "räksmörgås.txt"},
		{"mixed case media type", `data:Text/Plain;base64,aGVsbG8=`, "text/plain", ""},
	}

	for _, tt := range testCases {
		t.Run(tt.nameTest, func(t *testing.T) {
			attachmentEntry, err := NewAttachmentEntry(tt.inputData, t.TempDir()+string(os.PathSeparator))
			if err != nil {
				t.Fatalf("NewAttachmentEntry: %v", err)
			}
			if attachmentEntry.MimeInfo != tt.mimeInfoExpected {
				t.Errorf("MimeInfo got %q, want %q", attachmentEntry.MimeInfo, tt.mimeInfoExpected)
			}
			if attachmentEntry.FileName != tt.fileNameExpected {
				t.Errorf("FileName got %q, want %q", attachmentEntry.FileName, tt.fileNameExpected)
			}

			again, err := NewAttachmentEntry(attachmentEntry.toDataForSignal(), "")
			if err != nil {
				t.Fatalf("NewAttachmentEntry(%q): %v", attachmentEntry.toDataForSignal(), err)
			}
			if again.MimeInfo != attachmentEntry.MimeInfo || again.FileName != attachmentEntry.FileName || again.Base64 != attachmentEntry.Base64 {
				t.Errorf("toDataForSignal() = %q parses to %+v, want %+v", attachmentEntry.toDataForSignal(), again, attachmentEntry)
			}
		})
	}
}

func Test_Attachment_ExtractMetadata_RejectsInvalidMimeParameters(t *testing.T) {
	for _, inputData := range []string{
		"data:text/plain;filename=my file.txt;base64,aGVsbG8=",
		"data:text/plain;filename=räksmörgås.txt;base64,aGVsbG8=",
		"data:text/plain;filename=../../outside;base64,aGVsbG8=",
		"data:text/plain;filename=a.txt;filename=b.txt;base64,aGVsbG8=",
		"data:text/plain;filename=a.txt;extra;base64,aGVsbG8=",
		"data:;filename=a.txt;base64,aGVsbG8=",
	} {
		t.Run(inputData, func(t *testing.T) {
			if attachmentEntry, err := NewAttachmentEntry(inputData, ""); err == nil {
				t.Errorf("NewAttachmentEntry accepted it as %+v", attachmentEntry)
			}
		})
	}
}

func Test_Attachment_StoreBase64AsTemporaryFile_RejectsFileNamesWithPaths(t *testing.T) {
	for _, name := range []string{".", "..", "../../outside", "/outside", "dir/file", `dir\file`, "file\x00name"} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			tmpDir := filepath.Join(parent, "tmp") + string(os.PathSeparator)
			if err := os.Mkdir(tmpDir, 0o700); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(parent, "outside")
			if err := os.WriteFile(outside, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}

			attachmentEntry := &AttachmentEntry{Base64: "aGVsbG8=", FileName: name, attachmentTmpDir: tmpDir}
			if err := attachmentEntry.storeBase64AsTemporaryFile(); err == nil {
				t.Errorf("storeBase64AsTemporaryFile accepted filename %q", name)
			}
			attachmentEntry.cleanUp()

			entries, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("attachment tmp dir has entries %v", entries)
			}
			content, err := os.ReadFile(outside)
			if err != nil || string(content) != "original" {
				t.Errorf("file next to the tmp dir got %q, %v; want \"original\"", content, err)
			}
		})
	}
}

func Test_Send_RemovesAttachmentsWhenJsonRpcClientIsMissing(t *testing.T) {
	tmpDir := t.TempDir() + string(os.PathSeparator)
	signalClient := &SignalClient{
		attachmentTmpDir: tmpDir,
		signalCliMode:    JsonRpc,
		jsonRpc2Clients:  map[string]*JsonRpc2Client{},
	}

	_, err := signalClient.send(ds.SignalCliSendRequest{
		Number:            "+4915100000000",
		Recipients:        []string{"+4915100000001"},
		RecipientType:     ds.Number,
		Message:           "hello",
		Base64Attachments: []string{"data:text/plain;filename=hello.txt;base64,aGVsbG8="},
	})
	if err == nil {
		t.Fatal("send succeeded without a JSON-RPC client")
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("attachment tmp dir has entries %v after the failed send", entries)
	}
}

func Test_Attachment_IsVoiceNote(t *testing.T) {
	// base64 of a minimal WAV and JPEG header, so that the type can be detected from the content
	const wav = "UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAIA+AAACABAAZGF0YQAAAAA="
	const jpeg = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBD"

	tests := []struct {
		name        string
		attachments []string
		want        bool
	}{
		{"no attachments", []string{}, false},
		{"audio data uri", []string{"data:audio/aac;base64," + wav}, true},
		{"audio data uri with filename", []string{"data:audio/mp4;filename=note.m4a;base64," + wav}, true},
		{"uppercase audio data uri", []string{"data:AUDIO/AAC;base64," + wav}, true},
		{"plain base64 audio", []string{wav}, true},
		{"image data uri", []string{"data:image/jpeg;base64," + jpeg}, false},
		{"plain base64 image", []string{jpeg}, false},
		{"data uri wins over content", []string{"data:application/octet-stream;base64," + wav}, false},
		{"two audio attachments", []string{"data:audio/aac;base64," + wav, "data:audio/aac;base64," + wav}, false},
		{"audio and image", []string{"data:audio/aac;base64," + wav, "data:image/jpeg;base64," + jpeg}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := []AttachmentEntry{}
			for _, attachment := range tt.attachments {
				entry, err := NewAttachmentEntry(attachment, t.TempDir()+string(os.PathSeparator))
				if err != nil {
					t.Fatalf("NewAttachmentEntry: %v", err)
				}
				if err := entry.storeBase64AsTemporaryFile(); err != nil {
					t.Fatal(err)
				}
				defer entry.cleanUp()
				entries = append(entries, *entry)
			}

			if got := isVoiceNote(entries); got != tt.want {
				t.Errorf("isVoiceNote() got %v, want %v", got, tt.want)
			}
		})
	}
}
