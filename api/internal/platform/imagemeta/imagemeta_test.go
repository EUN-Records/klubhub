package imagemeta

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"reflect"
	"strings"
	"testing"
)

const secret = "GPS 50.4501N 30.5234E"

func picture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 40, 24))
	for x := range 40 {
		for y := range 24 {
			img.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 10), uint8(x * y), 255})
		}
	}
	return img
}

func segment(marker byte, body string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xFF, marker}, uint16(len(body)+2)), body...)
}

// exif builds an APP1 body: orientation 6 plus a tag holding the secret.
func exif(order binary.AppendByteOrder, mark string) string {
	b := order.AppendUint32(order.AppendUint16([]byte(mark), 42), 8)
	b = order.AppendUint16(b, 2)
	b = append(order.AppendUint32(order.AppendUint16(order.AppendUint16(b, 0x010E), 2), uint32(len(secret))), 38, 0, 0, 0)
	b = order.AppendUint16(order.AppendUint16(order.AppendUint32(order.AppendUint16(order.AppendUint16(b, 0x0112), 3), 1), 6), 0)
	return "Exif\x00\x00" + string(order.AppendUint32(b, 0)) + secret
}

func dirtyJPEG(t *testing.T, app1 string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, picture(), nil); err != nil {
		t.Fatal(err)
	}
	out := []byte{0xFF, 0xD8}
	for _, s := range [][]byte{
		segment(0xE0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x01\x01"+"RGB"),
		segment(0xE1, app1),
		segment(0xE1, "http://ns.adobe.com/xap/1.0/\x00"+secret),
		segment(0xE2, "ICC_PROFILE\x00\x01\x01profile"),
		segment(0xE2, "MPF\x00"+secret),
		segment(0xED, "Photoshop 3.0\x00"+secret),
		segment(0xFE, secret),
	} {
		out = append(out, s...)
	}
	return append(append(out, b.Bytes()[2:]...), "motion clip "+secret...)
}

func chunk(kind, body string) []byte {
	b := append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), kind+body...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func dirtyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, picture()); err != nil {
		t.Fatal(err)
	}
	const afterIHDR = 8 + 25
	out := bytes.Clone(b.Bytes()[:afterIHDR])
	for _, c := range [][]byte{chunk("eXIf", secret), chunk("tEXt", secret), chunk("iTXt", secret), chunk("pHYs", "\x00\x00\x0b\x13\x00\x00\x0b\x13\x01")} {
		out = append(out, c...)
	}
	return append(append(out, b.Bytes()[afterIHDR:]...), secret...)
}

func pixels(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestStripRemovesMetadataAndKeepsThePicture(t *testing.T) {
	for name, dirty := range map[string][]byte{
		"jpeg big endian":    dirtyJPEG(t, exif(binary.BigEndian, "MM")),
		"jpeg little endian": dirtyJPEG(t, exif(binary.LittleEndian, "II")),
		"png":                dirtyPNG(t),
	} {
		t.Run(name, func(t *testing.T) {
			clean, err := Strip(dirty)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(dirty, []byte(secret)) || bytes.Contains(clean, []byte(secret)) || bytes.Contains(clean, []byte("RGB\xFF")) {
				t.Fatal("metadata survived")
			}
			if !reflect.DeepEqual(pixels(t, dirty), pixels(t, clean)) {
				t.Fatal("pixels changed")
			}
			if again, err := Strip(clean); err != nil || !bytes.Equal(again, clean) {
				t.Fatalf("stripping twice must change nothing: %v", err)
			}
			if name == "png" {
				if !bytes.Contains(clean, []byte("pHYs")) {
					t.Fatal("print size lost")
				}
				return
			}
			if !bytes.Contains(clean, []byte("ICC_PROFILE\x00\x01\x01profile")) {
				t.Fatal("colour profile lost")
			}
			if i := bytes.Index(clean, []byte("Exif\x00\x00")); i < 0 || orientation(clean[i:]) != 6 {
				t.Fatal("orientation lost")
			}
		})
	}
}

func TestStripNeverPanicsOnBrokenFiles(t *testing.T) {
	if _, err := Strip([]byte("GIF89a")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	for _, data := range [][]byte{dirtyJPEG(t, exif(binary.BigEndian, "MM")), dirtyPNG(t)} {
		for n := range data {
			_, _ = Strip(data[:n])
			flipped := bytes.Clone(data)
			flipped[n] ^= 0xFF
			_, _ = Strip(flipped)
		}
	}
}

type fakeStore struct {
	objects map[string][]byte
	puts    int
	failGet bool
}

func (f *fakeStore) ListObjects(_ context.Context, _, prefix string) (keys []string, _ error) {
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func (f *fakeStore) GetObject(_ context.Context, _, key string) (io.ReadCloser, error) {
	if f.failGet {
		return nil, errors.New("storage down")
	}
	return io.NopCloser(bytes.NewReader(f.objects[key])), nil
}

func (f *fakeStore) PutObject(_ context.Context, _, key string, r io.Reader, _ int64, _ string) error {
	f.puts++
	f.objects[key], _ = io.ReadAll(r)
	return nil
}

func TestCleanStoredRunsOnceAndLeavesUnreadableFilesAlone(t *testing.T) {
	ctx := context.Background()
	receipt := dirtyPNG(t)
	f := &fakeStore{failGet: true, objects: map[string][]byte{
		"epk/photos/a.jpg":  dirtyJPEG(t, exif(binary.BigEndian, "MM")),
		"social/x/b.png":    dirtyPNG(t),
		"epk/photos/c.jpg":  []byte("broken"),
		"finance/entries/d": receipt,
	}}
	if _, _, err := CleanStored(ctx, f, "b", "epk/photos/", "social/"); err == nil || f.puts != 0 {
		t.Fatal("a storage error must stop the run without marking it done")
	}
	f.failGet = false
	cleaned, skipped, err := CleanStored(ctx, f, "b", "epk/photos/", "social/")
	if err != nil || cleaned != 2 || skipped != 1 {
		t.Fatalf("cleaned %d skipped %d err %v", cleaned, skipped, err)
	}
	if bytes.Contains(f.objects["epk/photos/a.jpg"], []byte(secret)) || bytes.Contains(f.objects["social/x/b.png"], []byte(secret)) {
		t.Fatal("metadata survived")
	}
	if string(f.objects["epk/photos/c.jpg"]) != "broken" || !bytes.Equal(f.objects["finance/entries/d"], receipt) {
		t.Fatal("touched a file it must leave alone")
	}
	puts := f.puts
	if _, _, err := CleanStored(ctx, f, "b", "epk/photos/"); err != nil || f.puts != puts {
		t.Fatal("second run must do nothing")
	}
}
