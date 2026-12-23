/*
 * Fetch one value from a JSON web service and keep it in a FujiNet app key.
 * Link with fujinet-lib.
 */
#include <atari.h>
#include <conio.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <fujinet-network.h>
#include <fujinet-fuji.h>

/* every call on one connection takes the same text */
#define SPEC        "N:HTTPS://api.open-meteo.com/v1/forecast" \
                    "?latitude=51.5&longitude=-0.1&current=temperature_2m"
#define QUERY       "/current/temperature_2m"
#define CREATOR_ID  0xF1A9      /* creator and app id together name the key file */
#define APP_ID      1
#define KEY_LAST    0

/* a query writes the whole answer, however long: ask for single values */
static char answer[256];
/* two bytes more than a key, as the header asks; writing always sends 64 */
static uint8_t key_data[MAX_APPKEY_LEN + 2];

/* code is the library's result; SIO status 138 means no device answered */
static void report(const char *what, int code)
{
    char digits[7];
    unsigned char sio_status = OS.dcb.dstats;   /* read before more SIO happens */

    cputs(what);
    cputs("\r\nError ");
    cputs(itoa(code, digits, 10));
    cputs(", SIO status ");
    cputs(utoa(sio_status, digits, 10));
    cputs("\r\n");
}

/* returns 1 when answer holds the value */
static unsigned char fetch_value(void)
{
    FN_ERR result;
    int16_t length;
    unsigned char found = 0;

    result = network_open(SPEC, OPEN_MODE_HTTP_GET, OPEN_TRANS_NONE);
    if (result != FN_ERR_OK)
    {
        report("Could not open the address.", result);
        return 0;
    }
    result = network_json_parse(SPEC);
    if (result != FN_ERR_OK)
    {
        report("The reply is not usable JSON.", result);
    }
    else if ((length = network_json_query(SPEC, QUERY, answer)) < 0)
    {
        report("The query failed.", -length);
    }
    else if (length == 0)       /* a wrong path or an error page */
    {
        cputs("The value is not in the reply.\r\n");
    }
    else
    {
        found = 1;
    }
    if (network_close(SPEC) != FN_ERR_OK)
    {
        cputs("Closing the connection failed.\r\n");
    }
    return found;
}

static void save_value(void)
{
    memset(key_data, 0, sizeof(key_data));
    strncpy((char *)key_data, answer, MAX_APPKEY_LEN);
    if (!fuji_write_appkey(KEY_LAST, strlen((char *)key_data), key_data))
    {
        cputs("Could not save (no SD card?).\r\n");
    }
}

static void show_saved(void)
{
    uint16_t count = 0;

    /* a key never written may read as a failure or as empty */
    if (!fuji_read_appkey(KEY_LAST, &count, key_data) ||
        count == 0 || count > MAX_APPKEY_LEN)
    {
        cputs("No saved value.\r\n");
        return;
    }
    key_data[count] = '\0';
    cputs("Saved value: ");
    cputs((char *)key_data);
    cputs("\r\n");
}

int main(void)
{
    fuji_set_appkey_details(CREATOR_ID, APP_ID, DEFAULT);
    cursor(0);

    for (;;)
    {
        clrscr();
        cputs("Temperature in London\r\n\r\nLoading...\r\n");
        if (network_init() != FN_ERR_OK)
        {
            cputs("No network device.\r\n");
        }
        else if (fetch_value())
        {
            cputs("Now: ");
            cputs(answer);
            cputs(" C\r\n");
            save_value();
        }
        show_saved();

        /*
         * cgetc() clears the inverse bit of the cell under the cursor, even a
         * hidden one: wait with the cursor on a blank cell, as it is here.
         */
        cputs("\r\nPress a key to try again.\r\n");
        cgetc();
    }
}
