;
; Display list interrupt for charset.c: new background and COLPF0 partway down
;

        .export         _dli_handler
        .import         _split_back, _split_fore
        .include        "atari.inc"

        .code

; The OS saves nothing for a DLI: push every register used, end with RTI.
.proc   _dli_handler
        pha
        txa
        pha
        lda     _split_back     ; load first: the time after WSYNC is short
        ldx     _split_fore
        sta     WSYNC           ; wait for the line to end, so no visible seam
        sta     COLBK           ; hardware registers: the shadows would only
        stx     COLPF0          ; take effect at the next frame
        pla
        tax
        pla
        rti
.endproc
