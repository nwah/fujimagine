; Keys, queued because the OS keeps only the last one, and a request to the
; FujiNet or a slide of the panel takes longer than the next key.
;
; cgetc() also waits for a key but first redraws the conio cursor, which clears
; the inverse bit of the screen cell under it even while the cursor is hidden.

        .export _system_key, _system_has_key
        .export key_collect

ICAX1Z  = $2A
CH      = $02FC
KEYBDV  = $E420

NO_KEY  = $FF
SLOTS   = 32                    ; a power of 2
CLICK   = 4                     ; blanks; longer than the OS's key click

        .bss

queue:  .res SLOTS

        .data

first:  .byte 0
next:   .byte 0
reading:                        ; blanks since the OS was given a key, plus one
        .byte 0

        .code

; uint8_t system_has_key(void);
_system_has_key:
        ldx #0
        lda first
        eor next                ; not 0 if there is a key
        rts

; char system_key(void): waits for a key and returns its ATASCII code.
_system_key:
        lda first
        cmp next
        beq _system_key
        lda #1                  ; from here on the queue is only fed to the OS
        sta reading
        jsr feed
        lda #12                 ; the handler expects an open for input
        sta ICAX1Z
        jsr get
        ldx #0
        stx reading
        rts
get:    lda KEYBDV+5            ; the vector holds the address less one
        pha
        lda KEYBDV+4
        pha
        rts

; Called in each vertical blank. May change all registers.
key_collect:
        lda reading
        beq collect
        ; The OS takes one key, clicks and returns, but after CAPS it waits for
        ; another. A key given during the click would lose its place.
        inc reading
        cmp #CLICK
        bcc done
        ldx #1
        stx reading
        lda CH
        cmp #NO_KEY
        beq feed
        rts
collect:
        lda CH
        cmp #NO_KEY
        beq done
        ldx next
        sta queue,x
        inx
        txa
        and #SLOTS-1
        cmp first
        beq done                ; full: it stays in CH
        sta next
        lda #NO_KEY
        sta CH
done:   rts

; Hand the oldest key to the OS.
feed:
        ldx first
        cpx next
        beq done
        lda queue,x
        inx
        pha
        txa
        and #SLOTS-1
        sta first
        pla
        ldx CH                  ; a key since the last blank is newer
        sta CH
        cpx #NO_KEY
        beq done
        txa
        ldx next
        sta queue,x
        inx
        txa
        and #SLOTS-1
        sta next                ; feed has just made room
        rts
