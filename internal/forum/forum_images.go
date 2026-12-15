package forum

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"

	"golang.org/x/image/draw"
)

const (
	forumFileMax  = 3 << 20
	forumPhotoMax = 3
)

var forumDecoder = make(chan struct{}, 1)

type forumImageData struct{ Full, Thumb []byte }

func forumReadImages(files []*multipart.FileHeader) ([]forumImageData, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if len(files) > forumPhotoMax {
		return nil, errors.New("每帖最多可上传 3 张图片")
	}
	select {
	case forumDecoder <- struct{}{}:
		defer func() { <-forumDecoder }()
	default:
		return nil, errors.New("正在处理其他图片，请稍后重试")
	}
	var data []forumImageData
	for _, file := range files {
		f, err := file.Open()
		if err != nil {
			return nil, errors.New("无法打开图片")
		}
		var img forumImageData
		img.Full, img.Thumb, err = forumEncodeImage(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		data = append(data, img)
	}
	return data, nil
}

// Only persist freshly encoded pixels. In particular EXIF, original filenames,
// appended data and user-provided MIME types never reach the download endpoint.
func forumEncodeImage(f io.ReadSeeker) ([]byte, []byte, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size > forumFileMax {
		return nil, nil, errors.New("单张图片不能超过 3 MB")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, nil, errors.New("请上传有效的 JPEG 或 PNG 图片")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 || cfg.Width*cfg.Height > 8000000 {
		return nil, nil, errors.New("图片不能超过 800 万像素，单边不能超过 6000 像素")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, nil, errors.New("图片损坏，请重新上传")
	}
	full, err := forumResize(src, 1920, 768<<10, 83)
	if err != nil {
		return nil, nil, err
	}
	if len(full) <= 32<<10 {
		return full, nil, nil
	}
	thumb, err := forumResize(src, 480, 32<<10, 75)
	if err != nil {
		thumb, err = forumResize(src, 240, 32<<10, 60)
	}
	return full, thumb, err
}

// Generate the preview once, so reading a thread requires no CPU-heavy resize.
func forumResize(src image.Image, edge, limit, quality int) ([]byte, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if longest := max(w, h); longest > edge {
		w, h = max(1, w*edge/longest), max(1, h*edge/longest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	for _, q := range []int{quality, quality * 3 / 4, quality / 2} {
		out.Reset()
		if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: q}); err != nil {
			return nil, errors.New("图片转换失败")
		}
		if out.Len() <= limit {
			return out.Bytes(), nil
		}
	}
	return nil, errors.New("图片压缩后仍过大，请缩小尺寸后重试")
}
