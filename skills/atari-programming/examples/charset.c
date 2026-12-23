/*
 * A redefined character set in ANTIC mode 4 (GRAPHICS 12: 40x24, four pixels
 * of two bits per character) and a display list interrupt for extra colours.
 *
 * Build: cl65 -t atari -O -Wl -D,__RESERVED_MEMORY__=0x0400 -o charset.xex
 *        charset.c charset_dli.s
 *
 * The linker symbol matters: this screen is slightly bigger than GRAPHICS 0, and
 * cc65 has claimed the memory right up to that screen for its stack, so without
 * the reserve the OS refuses the mode and _graphics() returns -1.
 */
#include <atari.h>
#include <conio.h>
#include <string.h>

#define FONT_SIZE    1024   /* 128 characters; must start on a 1K boundary */
#define ROM_FONT     ((const unsigned char *)0xE000)
#define COLUMNS      40
#define ROWS         24
/*
 * The OS list for this screen is 3 blank instructions, a 3-byte LMS for row 0,
 * then one byte per row. A DLI runs at the end of the line that carries the
 * bit, so flag row 11 to recolour from row 12 down.
 */
#define DLI_AT       (5 + 11)

void dli_handler(void);                 /* charset_dli.s */
unsigned char split_back = 0x02;        /* colours below the split */
unsigned char split_fore = 0x1A;

static unsigned char font_room[FONT_SIZE * 2 - 1];

/* tiles for character codes 1 to 4; bit pairs: 00 background, 01-11 playfield */
static const unsigned char tiles[4][8] = {
    { 0x11, 0x44, 0x55, 0x65, 0x59, 0x95, 0x55, 0x55 },     /* grass */
    { 0xA8, 0xA8, 0xA8, 0x00, 0x8A, 0x8A, 0x8A, 0x00 },     /* bricks */
    { 0x00, 0xC3, 0x3C, 0x00, 0x00, 0x3C, 0xC3, 0x00 },     /* waves */
    { 0x00, 0x3C, 0xFF, 0xFF, 0xFF, 0xFF, 0x3C, 0x00 }      /* ball */
};

/* each row repeats its 8 letters across the screen */
static const char *const scene[ROWS] = {
    "        ", "  o     ", "        ", "      O ", "        ", "        ",
    "   gg   ", "  gggg  ", "   bb   ", "   bb   ", "gggggggg", "bbbbbbbb",
    "        ", "  o     ", "      O ", "        ", "   gg   ", "  gggg  ",
    "   bb   ", "   bb   ", "gggggggg", "bbbbbbbb", "wwwwwwww", "wwwwwwww"
};

/*
 * Screen memory holds internal codes, not the ATASCII that cc65 puts in string
 * literals, so translate; never copy text straight to the screen.
 */
static unsigned char tile_code(char letter)
{
    switch (letter)
    {
    case 'g': return 1;
    case 'b': return 2;
    case 'w': return 3;
    case 'o': return 4;
    case 'O': return 4 | 0x80;          /* inverse: pairs of 11 use COLPF3 */
    default:  return 0;                 /* code 0 is the space */
    }
}

int main(void)
{
    static unsigned char *font, *screen, *dlist;
    static unsigned char row, col;

    if (_graphics(12 + 16) < 0)         /* +16: no text window */
    {
        cputs("No memory for the screen.");
        for (;;)
        {
        }
    }

    font = (unsigned char *)(((unsigned)font_room + FONT_SIZE - 1) & ~(FONT_SIZE - 1));
    memcpy(font, ROM_FONT, FONT_SIZE);
    memcpy(font + 8, tiles, sizeof(tiles));
    OS.chbas = (unsigned)font >> 8;     /* shadow of CHBASE; _graphics() resets it */

    OS.color0 = 0xC6;                   /* 01 green */
    OS.color1 = 0x24;                   /* 10 brown */
    OS.color2 = 0x88;                   /* 11 blue */
    OS.color3 = 0x36;                   /* 11 in inverse characters: red */
    OS.color4 = 0x92;                   /* 00 and border */

    screen = OS.savmsc;
    for (row = 0; row < ROWS; ++row)
    {
        for (col = 0; col < COLUMNS; ++col)
        {
            *screen++ = tile_code(scene[row][col & 7]);
        }
    }

    ANTIC.nmien = 0x40;                 /* DLI off while its vector is changed */
    OS.vdslst = dli_handler;
    dlist = (unsigned char *)OS.sdlst;
    dlist[DLI_AT] |= DL_DLI(0);
    ANTIC.nmien = 0xC0;                 /* vertical blank and DLI */

    /* the OS reloads the colour chips from the shadows every frame, so the */
    /* top of the screen gets its own colours back without a second DLI */
    for (;;)
    {
        OS.atract = 0;
    }
}
