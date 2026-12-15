package ocr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const modelSource = "https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/4.1.0"
const maxModelSize = 24 << 20

var ErrMissingModel = errors.New("缺少 OCR 语言包")

var modelChecksums = map[string]string{
	"eng":     "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2",
	"chi_sim": "a5fcb6f0db1e1d6d8522f39db4e848f05984669172e584e8d76b6b3141e1f730",
	"chi_tra": "529c5b5797d64b126065cd55f2bb4c7fd7b15790798091b1ff259941a829330b",
	"jpn":     "1f5de9236d2e85f5fdf4b3c500f2d4926f8d9449f28f5394472d9e8d83b91b4d",
	"kor":     "6b85e11d9bbf07863b97b3523b1b112844c43e713df8b66418a081fd1060b3b2",
}

type Models struct {
	Dir, BaseURL string
	client       *http.Client
}

var modelDownload = make(chan struct{}, 1)

func NewModels(dir string) Models {
	url := strings.TrimRight(strings.TrimSpace(os.Getenv("ONEPAGE_OCR_MODELS_URL")), "/")
	if url == "" {
		url = modelSource
	}
	return Models{Dir: dir, BaseURL: url, client: &http.Client{Timeout: 2 * time.Minute}}
}

func languages(language string) ([]string, error) {
	list := strings.Split(language, "+")
	if len(list) > 3 {
		return nil, errors.New("无效的 OCR 语言组合")
	}
	for _, code := range list {
		if modelChecksums[code] == "" {
			return nil, fmt.Errorf("未知 OCR 语言：%s", code)
		}
	}
	return list, nil
}

func (m Models) Check(ctx context.Context, language string) error {
	list, err := languages(language)
	if err != nil {
		return err
	}
	for _, code := range list {
		if err := verifyModel(ctx, filepath.Join(m.Dir, code+".traineddata"), modelChecksums[code]); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w（%s）：%w", ErrMissingModel, code, err)
		}
	}
	return nil
}

func verifyModel(ctx context.Context, path, expected string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxModelSize+1))
	if err != nil {
		return err
	}
	if n > maxModelSize || hex.EncodeToString(h.Sum(nil)) != expected {
		return errors.New("语言包 SHA-256 校验失败")
	}
	return ctx.Err()
}

// Fetch resumes any partial download, verifies the pinned checksum and
// publishes the file atomically. The progress callback may be nil.
func (m Models) Fetch(ctx context.Context, language string, progress func(code string, received, total int64)) error {
	list, err := languages(language)
	if err != nil {
		return err
	}
	select {
	case modelDownload <- struct{}{}:
		defer func() { <-modelDownload }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0700); err != nil {
		return err
	}
	for _, code := range list {
		path := filepath.Join(m.Dir, code+".traineddata")
		if verifyModel(ctx, path, modelChecksums[code]) == nil {
			continue
		}
		if err := m.fetchModel(ctx, code, path, progress); err != nil {
			return fmt.Errorf("下载 OCR 语言包 %s 失败：%w", code, err)
		}
	}
	return nil
}

func (m Models) fetchModel(ctx context.Context, code, path string, progress func(string, int64, int64)) error {
	partial := path + ".part"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if offset >= maxModelSize {
		if err := f.Truncate(0); err != nil {
			return err
		}
		offset = 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.BaseURL+"/"+code+".traineddata", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if offset <= 0 || !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
			return errors.New("服务器返回的续传范围无效")
		}
	case http.StatusOK:
		if err := f.Truncate(0); err != nil {
			return err
		}
		offset = 0
	default:
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			_ = f.Close()
			if verifyModel(ctx, partial, modelChecksums[code]) == nil {
				return publishModel(partial, path)
			}
			_ = os.Remove(partial)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	total := int64(-1)
	if resp.ContentLength >= 0 {
		total = offset + resp.ContentLength
	}
	if total > maxModelSize {
		return errors.New("语言包超过大小上限")
	}
	buf := make([]byte, 64<<10)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			offset += int64(n)
			if offset > maxModelSize {
				return errors.New("语言包超过大小上限")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			if progress != nil {
				progress(code, offset, total)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := verifyModel(ctx, partial, modelChecksums[code]); err != nil {
		if ctx.Err() == nil {
			_ = os.Remove(partial)
		}
		return err
	}
	return publishModel(partial, path)
}

func publishModel(partial, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(partial, path)
}
