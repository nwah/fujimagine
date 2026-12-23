; The server finds this tag in the disk image and patches the byte after it
; with the host slot that names it.

        .export _slot_byte

; A DOS sector carries 125 bytes of the file, so a tag split across two could
; not be found in the image. LOWCODE sits at a fixed place near the start of
; the file; the padding puts the tag at the start of a sector.
        .segment "LOWCODE"

        .res 14
        .byte "FUJIMAGINE-SLOT:"
_slot_byte:
        .byte 7
