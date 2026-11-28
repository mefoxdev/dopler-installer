# AppImage runtime

`runtime-x86_64` and `runtime-aarch64` are unmodified release binaries of
https://github.com/AppImage/type2-runtime (tag `continuous`, published
2026-10-19). They are the ELF prefix of every AppImage Dopler builds.

SHA-256:

    617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46  runtime-x86_64
    9a72a744d221576c9347ec074243acc5c3c7568896b12714e0e82e9f0bf47900  runtime-aarch64

The runtime is MIT-licensed and statically links third-party libraries
(libfuse, squashfuse, zstd, zlib, …) under their own licenses; see the
upstream repository for the complete list and the source code. It is a
separate program that Dopler only concatenates with the squashfs image; it
is not part of Dopler's own code.
