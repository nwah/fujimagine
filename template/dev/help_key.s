; The HELP key leaves the app and brings back the Fujimagine editor.
;
; Linking this file is all it takes: it starts by itself before main(). It sits
; in the keyboard interrupt, so it costs no time and works while the app is
; busy. It needs the OS ROM and keyboard interrupts switched on, and an app that
; sets VKEYBD ($0208) itself must jump to the address it found there.

        .constructor install

CRITIC  = $42
SOUNDR  = $41
VKEYBD  = $0208
VVBLKI  = $0222
VVBLKD  = $0224
DDEVIC  = $0300
DUNIT   = $0301
DCOMND  = $0302
DSTATS  = $0303
DTIMLO  = $0306
DBYTLO  = $0308
DBYTHI  = $0309
DAUX1   = $030A
DAUX2   = $030B
AUDF1   = $D200
KBCODE  = $D209
PORTB   = $D301
NMIEN   = $D40E
SYSVBV  = $E45F
XITVBV  = $E462
SIOV    = $E459
COLDSV  = $E477

KEY_HELP      = $11
KEY_MASK      = $3F     ; without SHIFT and CONTROL
FUJI_DEVICE   = $70
SET_BOOT_MODE = $D6     ; boot mode 0 is CONFIG, or what replaces it

        .segment "RODATA"

; The server finds this text and sets the byte after it: 1 if the editor is what
; the FujiNet starts instead of CONFIG, 0 if it is only in drive 1.
        .byte "FUJIMAGINE-HELP:"
boots_editor:
        .byte 0

        .data

chained:
        .word 0

        .code

install:
        php
        sei
        lda VKEYBD
        sta chained
        lda VKEYBD+1
        sta chained+1
        lda #<handler
        sta VKEYBD
        lda #>handler
        sta VKEYBD+1
        plp
        rts

; The OS has pushed A.
handler:
        lda KBCODE
        and #KEY_MASK
        cmp #KEY_HELP
        beq leave
        jmp (chained)

; Whatever the app was doing, make the machine fit for SIO again.
leave:
        cld
        ldx #$FF
        txs
        inx
        stx NMIEN
        stx CRITIC
        stx SOUNDR
        dex
        stx PORTB               ; OS ROM on, BASIC off
        ldx #8
        lda #0
silence:
        sta AUDF1,x
        dex
        bpl silence
        lda #<SYSVBV            ; SIO's timeout counts in the OS's own routine
        sta VVBLKI
        lda #>SYSVBV
        sta VVBLKI+1
        lda #<XITVBV
        sta VVBLKD
        lda #>XITVBV
        sta VVBLKD+1
        lda #$40
        sta NMIEN
        cli

        lda boots_editor
        beq restart
        lda #FUJI_DEVICE
        sta DDEVIC
        lda #1
        sta DUNIT
        lda #SET_BOOT_MODE
        sta DCOMND
        lda #8
        sta DTIMLO
        lda #0
        sta DSTATS              ; no data
        sta DBYTLO
        sta DBYTHI
        sta DAUX1
        sta DAUX2
        jsr SIOV
restart:
        jmp COLDSV
