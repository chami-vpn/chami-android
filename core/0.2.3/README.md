# Go-обвязка ядра ChaMi VPN для Android 0.2.3

В APK **0.2.3** используется та же [Go-обвязка](../0.1.4/android/native/), что и в выпуске **0.1.4**. В её [go.mod](../0.1.4/android/native/go.mod) и [go.sum](../0.1.4/android/native/go.sum) зафиксированы зависимости, включая [Xray-core на коммите `46dd682efc7f`](https://github.com/chami-vpn/chami-core/tree/46dd682efc7f855f37919d6af941d96c6048c78d). [Лицензии и уведомления для 0.2.3](../../THIRD_PARTY_NOTICES.md)

## Соберите библиотеку

Выполните [шаги сборки библиотеки](../0.1.4/README.md#соберите-библиотеку) в папке `core/0.1.4`. Скрипт соберёт `build/libv2ray.aar` с библиотекой `libgojni.so`.

## Перепакуйте APK и подпишите своим ключом

Скачайте [ChaMi-Android.apk для 0.2.3](https://github.com/chami-vpn/chami-android/releases/download/v0.2.3/ChaMi-Android.apk) и поместите его в `core/0.1.4`. SHA‑256 файла:

```text
63a6af5ec42faff753649b3211ebb2253e5c3dd748a48ed652d3db5708bf6f80
```

Запустите из этой папки:

```sh
python3 tools/repack-apk.py ChaMi-Android.apk build/libv2ray.aar build/unsigned.apk
```

Затем выполните [выравнивание и подпись APK](../0.1.4/README.md#перепакуйте-apk-и-подпишите-своим-ключом) по командам, начиная с настройки `bt`. Используйте тестовое устройство или эмулятор без официальной версии ChaMi VPN.
