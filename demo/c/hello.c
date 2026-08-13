/* C binary — appends a wall line using only C stdlib. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#if defined(_WIN32)
#include <direct.h>
#else
#include <sys/stat.h>
#endif

int main(void) {
    const char *root = getenv("DOCUMENT_ROOT");
    if (!root || !root[0]) root = ".";
    const char *pi = getenv("PATH_INFO");
    if (!pi) pi = "";

    char data[1024], wall[1100];
#if defined(_WIN32)
    snprintf(data, sizeof data, "%s\\data", root);
    _mkdir(data);
    snprintf(wall, sizeof wall, "%s\\wall.jsonl", data);
#else
    snprintf(data, sizeof data, "%s/data", root);
    mkdir(data, 0755);
    snprintf(wall, sizeof wall, "%s/wall.jsonl", data);
#endif

    time_t now = time(NULL);
    struct tm *tm = gmtime(&now);
    char ts[32];
    strftime(ts, sizeof ts, "%Y-%m-%dT%H:%M:%SZ", tm);

    FILE *f = fopen(wall, "a");
    if (f) {
        fprintf(f,
            "{\"ts\":\"%s\",\"from\":\"c-bin\",\"text\":\"C binary stamped the wall\",\"path\":\"%s\",\"role\":\"stamp\"}\n",
            ts, pi);
        fclose(f);
    }

    long bytes = 0;
    f = fopen(wall, "rb");
    if (f) {
        fseek(f, 0, SEEK_END);
        bytes = ftell(f);
        fclose(f);
    }

    printf("Content-Type: text/html; charset=utf-8\r\n\r\n");
    printf("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">"
           "<title>C</title><link rel=\"stylesheet\" href=\"/assets/style.css\"></head><body>\n");
    printf("<p class=\"pill\">c · stamp</p>\n");
    printf("<h1>C stamped the shared wall</h1>\n");
    printf("<div class=\"card\"><p>wall.jsonl is now <strong>%ld</strong> bytes.</p>\n", bytes);
    printf("<p class=\"muted\">PATH_INFO=<code>%s</code></p></div>\n", pi);
    printf("<p><a href=\"/board\">ERB board</a> · <a href=\"/pl/hello\">Perl stats</a> · "
           "<a href=\"/bin/gohello/after-c\">Go checksum</a> · <a href=\"/\">hub</a></p>\n");
    printf("</body></html>\n");
    return 0;
}
