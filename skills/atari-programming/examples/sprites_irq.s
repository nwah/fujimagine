;
; Deferred vertical blank routine for sprites.c
;

        .export         _vbi_install
        .import         _player_x, _bounce_x
        .include        "atari.inc"

        .code

; void vbi_install(void)
; SETVBV changes the two-byte vector safely; poking it directly can be
; interrupted halfway. A = 7 selects the deferred vector, X/Y = high/low.
.proc   _vbi_install
        lda     #7
        ldx     #>deferred
        ldy     #<deferred
        jmp     SETVBV          ; $E45C
.endproc

; Horizontal positions have no OS shadow, so write them here, off screen.
; The OS saves A, X and Y; cc65's zero page is not saved, so no C code here.
; The OS skips the deferred stage during disk and network transfers.
.proc   deferred
        lda     _player_x
        sta     HPOSP0
        lda     _bounce_x
        sta     HPOSP1
        jmp     XITVBV          ; $E462
.endproc
