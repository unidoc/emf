# internal/draw2d

The parts of [github.com/llgcode/draw2d](https://github.com/llgcode/draw2d) that
emf draws with, copied from v0.0.0-20240627062922-0ed1ff131195 under its BSD
license (see [LICENSE](LICENSE)).

Copied unchanged except for import paths:

- `matrix.go`, `path.go`
- `draw2dbase/`: `curve.go`, `dasher.go`, `demux_flattener.go`, `flattener.go`, `stroker.go`
- `draw2dimg/ftpath.go`

Trimmed:

- `draw2d.go`: only the `FillRule`, `LineCap` and `LineJoin` types.
- `draw2dbase/stack_gc.go`: no font state.
- `draw2dimg/ftgc.go`: only the constructors, `Stroke`, `Fill` and `FillStroke`;
  no text, fonts, `DrawImage` or `Clear`.

`raster` comes from github.com/unidoc/freetype, whose `raster` package is
identical to github.com/golang/freetype's.
