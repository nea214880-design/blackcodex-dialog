package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
)

func TestCatalogueAndVariants(t *testing.T) {
	if len(stickers) != 24 || !stickers["line-hello"] || len(strings.Fields(emojiSet)) != 182 {
		t.Fatal("catalogue mismatch")
	}
	for _, id := range []string{"line-ravenup", "line-ravenlove", "line-ravenangry", "line-ravensad", "line-raventhink", "line-ravencool", "line-ravenlaugh", "line-ravenshock", "line-ravensleep", "line-ravengift", "line-raventree", "line-raventoast"} {
		if !stickers[id] {
			t.Fatalf("missing sticker: %s", id)
		}
	}
	if stickers["line-ravenunknown"] || stickers["../x"] {
		t.Fatal("unexpected sticker accepted")
	}
	for _, emoji := range []string{"👍", "❤️", "😂", "😮", "😢", "🎉", "👍🏾", "👩‍💻", "🇷🇺", "👨‍👩‍👧‍👦"} {
		if reactionEmoji[emoji] != emoji {
			t.Fatalf("missing %s", emoji)
		}
	}
	if reactionEmoji["❤"] != "❤️" || reactionEmoji["👍👍"] != "" || reactionEmoji["привет"] != "" {
		t.Fatal("invalid emoji resolution")
	}
}
func TestReactionList(t *testing.T) {
	input := []rowReaction{{reactor{1, "Алла", "alla"}, "❤️"}, {reactor{2, "Юрий", "yuri"}, "❤️"}, {reactor{1, "Алла", "alla"}, "👍"}}
	got := aggregate(input, 2)
	if len(got) != 2 || got[0].Count != 2 || len(got[0].Users) != 2 || !got[0].Mine || got[1].Mine || got[1].Count != 1 {
		t.Fatal(got)
	}
}
func TestAnimatedGIF(t *testing.T) {
	for _, n := range []int{1, 2, maxGIFFrames, maxGIFFrames + 1} {
		anim := &gif.GIF{}
		for i := 0; i < n; i++ {
			frame := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.White, color.Black})
			frame.SetColorIndex(1, 1, uint8(i%2))
			anim.Image = append(anim.Image, frame)
			anim.Delay = append(anim.Delay, 10)
		}
		var buf bytes.Buffer
		if e := gif.EncodeAll(&buf, anim); e != nil {
			t.Fatal(e)
		}
		accepted := sniffAttachment("Анимация.gif", buf.Bytes(), false, false) == "image/gif"
		if accepted != (n <= maxGIFFrames) {
			t.Fatalf("frames: %d", n)
		}
	}
}

func TestRegisterApplicationRoutes(t *testing.T) {
	// ServeMux panics on conflicting method and path patterns during startup.
	s := server{}
	if s.routes() == nil {
		t.Fatal("missing routes")
	}
}
