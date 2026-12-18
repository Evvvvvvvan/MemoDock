#pragma once

char *MDMath(const char *path, const char *json);
void MDMenuInstall(int english);
void MDAlert(const char *message);
int MDLogin(int enabled);
int MDOpen(const char *path, int external);
int MDCopy(const char *text);
int MDIcon(const char *path, unsigned char *pixels, int size);
void MDRaise(int pid);
char *MDPanel(int kind, const char *title);
int MDConfirm(const char *title, const char *details, int english);
int MDImage(const char *path, unsigned char *pixels, int size, int *width, int *height);
