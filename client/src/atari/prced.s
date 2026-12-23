; SIO PROCEED interrupt: note that FujiNet has something for us.

        .export _prced_install, _prced_enable, _prced_remove, _prced_flag

VPRCED  = $0202
PACTL   = $D302

        .bss

_prced_flag:
        .res 1
old_vector:
        .res 2

        .code

_prced_install:
        sei
        lda VPRCED
        sta old_vector
        lda VPRCED+1
        sta old_vector+1
        lda #<handler
        sta VPRCED
        lda #>handler
        sta VPRCED+1
        cli
        ; fall through

_prced_enable:
        sei
        lda PACTL
        ora #$01
        sta PACTL
        cli
        rts

_prced_remove:
        sei
        lda PACTL
        and #$FE
        sta PACTL
        lda old_vector
        sta VPRCED
        lda old_vector+1
        sta VPRCED+1
        cli
        rts

; The OS pushes A before jumping through VPRCED.
handler:
        lda #1
        sta _prced_flag
        pla
        rti
