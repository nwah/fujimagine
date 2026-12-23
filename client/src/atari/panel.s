; Two text layers: a black one behind, and the blue panel, which slides down to
; uncover it. Between the two lie 0 to 7 one-line blank entries of the display
; list, so the panel moves by single scan lines.
;
; Every row has its own address in the display list, which is made anew for each
; step in the one of two buffers that ANTIC does not use.

        .export _panel_init, _panel_slide, _panel_remove
        .export _panel_offset, _panel_back

        .import key_collect
        .importzp ptr1, ptr2, tmp1, tmp2, tmp3, tmp4

RTCLOK  = $14
DRKMSK  = $4E
COLRSH  = $4F
SAVMSC  = $58
VDSLST  = $0200
VVBLKI  = $0222
SDLSTL  = $0230
COLOR1  = $02C5
COLOR2  = $02C6
COLPF1  = $D017
COLPF2  = $D018
VSCROL  = $D405
WSYNC   = $D40A
NMIEN   = $D40E

PANEL_TEXT = $CA                ; the colors of BASIC's screen
PANEL_BACK = $94

COLS    = 40
HEIGHT  = 192
FASTEST = 7                     ; scan lines a frame

BLANK_8 = $70
TEXT    = $42                   ; mode 2 with an address
SCROLL  = $20
NOTIFY  = $80
JUMP    = $41

        .bss

_panel_offset:                  ; scan lines of the back layer in view
        .res 1
_panel_back:
        .res COLS * 24
        ; ANTIC reads the wrong bytes in a row that crosses a 4K boundary.
        .assert (_panel_back & $F000) = ((_panel_back + COLS * 24 - 1) & $F000), lderror, "panel_back crosses 4K"
lists:                          ; holds one aligned page: two lists of 128 bytes
        .res 511
list_page:
        .res 1
list_half:
        .res 1
chained:
        .res 2
origin:
        .res 1
target:
        .res 1
cut_next:                       ; scan lines of the panel's last row, less one
        .res 1
cut_now:
        .res 1

        .code

; void panel_init(void): the OS's screen becomes the panel, covering all.
_panel_init:
        lda #>(lists + 255)
        sta list_page
        lda #0
        sta list_half
        sta _panel_offset
        sta cut_next
        jsr build
        jsr frame               ; the new list is in use after the next blank
        sei
        lda VVBLKI
        sta chained
        lda VVBLKI+1
        sta chained+1
        cli
        jsr frame               ; far from the next blank, so not half written
        lda #<blank
        sta VVBLKI
        lda #>blank
        sta VVBLKI+1
        jsr frame
        lda #$C0
        sta NMIEN
        rts

; void panel_remove(void): before the machine is restarted.
_panel_remove:
        jsr frame
        lda #$40
        sta NMIEN
        lda chained
        sta VVBLKI
        lda chained+1
        sta VVBLKI+1
        rts

; void __fastcall__ panel_slide(uint8_t offset): returns when it is there.
_panel_slide:
        sta target
        lda _panel_offset
        sta origin
step:
        lda _panel_offset
        cmp target
        beq arrived
        ; Speed grows with the way behind and shrinks with the way ahead.
        sec
        sbc origin
        jsr distance
        sta tmp1
        lda _panel_offset
        sec
        sbc target
        jsr distance
        cmp tmp1
        bcc nearer
        lda tmp1
nearer:
        lsr a
        lsr a
        lsr a
        clc
        adc #1
        cmp #FASTEST
        bcc speed
        lda #FASTEST
speed:
        sta tmp1
        lda _panel_offset
        cmp target
        bcs up
        adc tmp1                ; carry is clear
        jmp moved
up:
        sbc tmp1                ; carry is set
moved:
        sta _panel_offset
        jsr frame
        jsr build
        jmp step
arrived:
        rts

; The absolute value of a difference, whose carry says if it is negative.
distance:
        bcs positive
        eor #$FF
        adc #1                  ; carry is clear
positive:
        rts

frame:
        lda RTCLOK
same:
        cmp RTCLOK
        beq same
        rts

; Make the list for _panel_offset and have the next vertical blank use it.
build:
        lda list_page
        sta ptr1+1
        lda list_half
        eor #$80
        sta list_half
        sta ptr1
        ldy #0
        lda #BLANK_8
        sta (ptr1),y
        iny
        sta (ptr1),y
        iny
        sta (ptr1),y            ; y stays at the last entry of the back layer

        lda #<_panel_back
        sta ptr2
        lda #>_panel_back
        sta ptr2+1
        lda _panel_offset
        lsr a
        lsr a
        lsr a
        sta tmp2                ; whole rows of the back layer
        beq back_done
back_row:
        lda #TEXT
        jsr row
        dec tmp2
        bne back_row
        dey                     ; to the entry of the last row
        dey
back_done:
        lda _panel_offset
        and #7
        beq notify
        iny
        cpy #3
        beq part                ; no rows before it
        iny
        iny
part:
        sec
        sbc #1
        asl a
        asl a
        asl a
        asl a
        sta (ptr1),y
notify:                         ; the panel's colors start after this entry
        lda (ptr1),y
        ora #NOTIFY
        sta (ptr1),y
        and #$0F
        beq no_address          ; blank lines are one byte, rows three
        iny
        iny
no_address:

        lda SAVMSC
        sta ptr2
        lda SAVMSC+1
        sta ptr2+1
        lda #HEIGHT
        sec
        sbc _panel_offset
        pha
        lsr a
        lsr a
        lsr a
        sta tmp2                ; whole rows of the panel
        pla
        and #7
        sta tmp3                ; scan lines of one more
        lda tmp2
        beq finish              ; too little to be worth cutting a row
panel_row:
        lda #TEXT
        ldx tmp2
        cpx #1
        bne whole
        ldx tmp3
        beq whole
        ; The row before a cut one starts a scrolled region, which ends in the
        ; cut row after as many lines as VSCROL then says.
        lda #TEXT | SCROLL | NOTIFY
whole:
        jsr row
        dec tmp2
        bne panel_row
        ldx tmp3
        beq finish
        dex
        stx tmp4
        lda #TEXT
        jsr row
        lda tmp4
        sta cut_next
finish:
        iny
        lda #JUMP
        sta (ptr1),y
        iny
        lda ptr1
        sta (ptr1),y
        iny
        lda ptr1+1
        sta (ptr1),y
        lda ptr1
        sta SDLSTL
        lda ptr1+1
        sta SDLSTL+1
        rts

; Add the instruction in A with the address in ptr2, and go on to the next row.
; Y is the last byte written, before and after.
row:
        iny
        sta (ptr1),y
        iny
        lda ptr2
        sta (ptr1),y
        iny
        lda ptr2+1
        sta (ptr1),y
        lda ptr2
        clc
        adc #COLS
        sta ptr2
        bcc same_page
        inc ptr2+1
same_page:
        rts

; Immediate vertical blank. The OS does not copy the colors while SIO is busy,
; so the back layer would be shown in the panel's.
blank:
        lda #<panel_starts
        sta VDSLST
        lda #>panel_starts
        sta VDSLST+1
        lda #0
        sta VSCROL
        lda cut_next
        sta cut_now
        lda COLOR1
        eor COLRSH
        and DRKMSK
        sta COLPF1
        lda COLOR2
        eor COLRSH
        and DRKMSK
        sta COLPF2
        jsr key_collect
        jmp (chained)

panel_starts:
        pha
        txa
        pha
        lda #<row_cut
        sta VDSLST
        lda #>row_cut
        sta VDSLST+1
        lda #PANEL_TEXT
        eor COLRSH              ; so that it also dims when nobody is there
        and DRKMSK
        tax
        lda #PANEL_BACK
        eor COLRSH
        and DRKMSK
        sta WSYNC
        sta COLPF2
        stx COLPF1
        pla
        tax
        pla
        rti

row_cut:
        pha
        lda cut_now
        sta VSCROL
        pla
        rti
