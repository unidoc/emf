# Emf

Enhanced Metafile Format ([MS-EMF](https://docs.microsoft.com/en-us/openspecs/windows_protocols/ms-emf/)) reader and converter. Supports only png output.

## Installation

    go get github.com/pzinovkin/emf/cmd/emftopng

## Usage

Calling by passing file path as an argument will generate image in the folder next to source emf file.

    emftopng /path/to/image.emf

Also supports stdin. Image will be written to stdout.

    emftopng < image.emf > image.png

## Credits

Credits to [github.com/pzinovkin/emf](github.com/pzinovkin/emf) for the awesome work of this emf package.
Removed the `vendor` folder to make it work with go modules import.

The drawing code in `internal/draw2d` is a subset of [github.com/llgcode/draw2d](https://github.com/llgcode/draw2d)
(v0.0.0-20240627062922-0ed1ff131195), used under its BSD license: see `internal/draw2d/LICENSE`.

The rasterizer in `internal/raster` is a modified subset of [github.com/unidoc/freetype](https://github.com/unidoc/freetype)
(v0.2.5), used under the FreeType License: see `internal/raster/LICENSE`.

The bitmap scaler in `internal/downscale` is a modified subset of [golang.org/x/image/draw](https://pkg.go.dev/golang.org/x/image/draw),
used under its BSD license: see `internal/downscale/LICENSE`.
