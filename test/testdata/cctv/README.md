# C2SP CCTV age test vectors (vendored)

Source: https://github.com/C2SP/CCTV/tree/main/age/testdata
Commit: b88c4b206254ac543df240097e0f1fcc6a664821 (vendored 2026, 147 vectors)
(age v1.4.0 itself tests against c2sp.org/CCTV/age v0.0.0-20260829155415-4448f2097b2d.)

Format: see https://github.com/C2SP/CCTV/blob/main/age/README.md — a textual
header (`expect`, `payload`, `identity`, `passphrase`, `armored`, `compressed`,
`file key`, `comment`), an empty line, then the (possibly zlib-compressed) age file.
Run by `test/cctv` (`go test ./test/cctv/`).

To update: copy `age/testdata/*` from a newer CCTV checkout into `age/` here,
then update the commit above.

## License

The vectors are available under the terms of the Zero-Clause BSD, CC0 1.0, or
Unlicense license, to your choice. AgeDesk uses them under 0BSD:

Copyright (c) 2022 The age Authors

Permission to use, copy, modify, and/or distribute this software for any purpose
with or without fee is hereby granted.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND
FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS
OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER
TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF
THIS SOFTWARE.
