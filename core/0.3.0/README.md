# Go-обвязка ядра ChaMi VPN для Android 0.3.0

В APK **0.3.0** используется та же [Go-обвязка](../0.2.6/android/native/), что и в выпуске **0.2.6**. В её [go.mod](../0.2.6/android/native/go.mod) и [go.sum](../0.2.6/android/native/go.sum) зафиксированы зависимости, включая [Xray-core на коммите `964e5f5b457e`](https://github.com/chami-vpn/chami-core/tree/964e5f5b457e4e2f36b470a7f753cec6acd706a6). [Лицензии и уведомления для 0.3.0](https://github.com/chami-vpn/chami-android/blob/dce1f6fbdbc63d8eece12d8dfce6c861da4fb512/THIRD_PARTY_NOTICES.md)

## Соберите библиотеку

Выполните [шаги сборки библиотеки](../0.2.6/README.md#соберите-библиотеку) в папке `core/0.2.6`. Скрипт соберёт `build/libv2ray.aar` с библиотекой `libgojni.so`.

## Перепакуйте APK и подпишите своим ключом

Скачайте [ChaMi-Android.apk для 0.3.0](https://github.com/chami-vpn/chami-android/releases/download/v0.3.0/ChaMi-Android.apk) и поместите его в `core/0.2.6`. SHA‑256 файла:

```text
6f112898f4142aac7d67258cc70f1be8b85712cfd7add25f548eee041d492549
```

Запустите из этой папки:

```sh
python3 tools/repack-apk.py ChaMi-Android.apk build/libv2ray.aar build/unsigned.apk
```

Затем выполните [выравнивание и подпись APK](../0.2.6/README.md#перепакуйте-apk-и-подпишите-своим-ключом) по командам, начиная с настройки `bt`. Используйте тестовое устройство или эмулятор без официальной версии ChaMi VPN.
