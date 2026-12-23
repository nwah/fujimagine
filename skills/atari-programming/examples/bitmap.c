/*
 * Bitmap graphics in GRAPHICS 15 (ANTIC mode E): 160x192, four colours, 40
 * bytes a line, with fast pixels and horizontal lines.
 *
 * Build: cl65 -t atari -O -Wl -D,__RESERVED_MEMORY__=0x2000 -o bitmap.xex bitmap.c
 *
 * The linker symbol matters: the screen takes 8K below $C000, which cc65 would
 * otherwise claim for its stack; the OS then refuses the mode and _graphics()
 * returns -1.
 */
#include <atari.h>
#include <conio.h>
#include <string.h>

#define WIDTH        160
#define HEIGHT       192
#define LINE_BYTES   40

static unsigned char *row_start[HEIGHT];

static const unsigned char pixel_mask[4] = { 0xC0, 0x30, 0x0C, 0x03 };
static const unsigned char solid_byte[4] = { 0x00, 0x55, 0xAA, 0xFF };

/*
 * ANTIC cannot count past a 4K boundary, so the 7680-byte screen needs a second
 * load address (LMS) in its display list. Read the row addresses from the list
 * itself; then it does not matter where the OS put the break.
 */
static void find_rows(void)
{
    const unsigned char *dlist = (const unsigned char *)OS.sdlst;
    unsigned char *line = OS.savmsc;
    unsigned char instr;
    unsigned char row = 0;

    while (row < HEIGHT)
    {
        instr = *dlist++;
        if ((instr & 0x0F) == 0)            /* blank lines show no memory */
        {
            continue;
        }
        if (instr & 0x40)                   /* LMS: a new address follows */
        {
            line = *(unsigned char *const *)dlist;
            dlist += 2;
        }
        row_start[row] = line;
        line += LINE_BYTES;
        ++row;
    }
}

/* colour 0 is the background; 1 to 3 are OS.color0 to OS.color2 */
static void plot(unsigned char xpos, unsigned char ypos, unsigned char colour)
{
    unsigned char *dest = row_start[ypos] + (xpos >> 2);
    unsigned char mask = pixel_mask[xpos & 3];

    *dest = (*dest & ~mask) | (solid_byte[colour] & mask);
}

/* pixel by pixel only up to a byte boundary; then four pixels per byte */
static void hline(unsigned char xpos, unsigned char ypos, unsigned char width,
                  unsigned char colour)
{
    while (width && (xpos & 3))
    {
        plot(xpos, ypos, colour);
        ++xpos;
        --width;
    }
    memset(row_start[ypos] + (xpos >> 2), solid_byte[colour], width >> 2);
    xpos += width & ~3;
    width &= 3;
    while (width)
    {
        plot(xpos, ypos, colour);
        ++xpos;
        --width;
    }
}

int main(void)
{
    static unsigned char ypos, bar;

    if (_graphics(15 + 16) < 0)             /* +16: no text window */
    {
        cputs("No memory for the screen.");
        for (;;)
        {
        }
    }
    find_rows();

    OS.color0 = 0x36;                       /* red */
    OS.color1 = 0xC8;                       /* green */
    OS.color2 = 0x1C;                       /* yellow */
    OS.color4 = 0x00;                       /* black background */

    /* frame: every row is touched, so a wrong row address would show */
    hline(0, 0, WIDTH, 3);
    hline(0, HEIGHT - 1, WIDTH, 3);
    for (ypos = 0; ypos < HEIGHT; ++ypos)
    {
        plot(0, ypos, 3);
        plot(WIDTH - 1, ypos, 3);
    }

    /* bars with ends off the byte boundaries, crossing the middle of the screen */
    for (ypos = 40; ypos < 152; ++ypos)
    {
        bar = (ypos - 40) >> 4;             /* 16 lines per bar */
        hline(13, ypos, 30 + bar * 19, 1 + bar % 3);
    }

    for (ypos = 1; ypos < 160; ++ypos)
    {
        plot(ypos, ypos, 2);
    }

    for (;;)
    {
        OS.atract = 0;                      /* no dimming while on show */
    }
}
