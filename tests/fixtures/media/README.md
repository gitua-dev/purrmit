# Real images and fonts

Real media files for the rule that decides when a file that is not text is inert: an image that
a parse of the whole file accepts (PNG, JPEG, GIF, WebP, icon) stays inert, a crafted one with a
script in a text chunk or after its end does not. Fonts, sounds and videos are not parsed, so
they are never inert. Sources and licences are in `../THIRD_PARTY.md`, section "Images and fonts".

| File | What it shows |
|---|---|
| `video-005.gray.png` | A PNG with `tEXt` chunks: text a format keeps of its own, so not inert. |
| `kenpixel.ttf` | A TrueType font whose tables hold line breaks next to letters: not parsed, not inert. |
| `benchPaletted.png` | A PNG with a palette and the chunks `sRGB`, `bKGD`, `pHYs`, `tIME`: inert. |
| `video-001.jpeg` | A baseline JPEG with a JFIF segment: inert. |
| `video-001.progressive.jpeg` | A progressive JPEG (many scans): inert. |
| `video-001.gif` | A GIF with a graphic control extension: inert. |
| `grpc-gateway-favicon.ico` | An icon of three 32-bit bitmaps, two of them with zero padding after their mask: inert. |
