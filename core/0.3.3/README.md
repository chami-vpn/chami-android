# Go-обвязка ядра ChaMi VPN для Android 0.3.3

В APK **0.3.3** используется та же [Go-обвязка](../0.2.6/android/native/), что и в выпуске **0.2.6**. В её [go.mod](../0.2.6/android/native/go.mod) и [go.sum](../0.2.6/android/native/go.sum) зафиксированы зависимости, включая [Xray-core на коммите `964e5f5b457e`](https://github.com/chami-vpn/chami-core/tree/964e5f5b457e4e2f36b470a7f753cec6acd706a6). [Лицензии и уведомления для 0.3.3](https://github.com/chami-vpn/chami-android/blob/95c38fb09878e3abc92de0ba720d48c5fe0eba7c/THIRD_PARTY_NOTICES.md)

## Соберите библиотеку

Выполните [шаги сборки библиотеки](../0.2.6/README.md#соберите-библиотеку) в папке `core/0.2.6`. Скрипт соберёт `build/libv2ray.aar` с библиотекой `libgojni.so`.

## Перепакуйте APK и подпишите своим ключом

Скачайте [ChaMi-Android.apk для 0.3.3](https://github.com/chami-vpn/chami-android/releases/download/v0.3.3/ChaMi-Android.apk) и поместите его в `core/0.2.6`. SHA‑256 файла:

```text
65d685cea69335c7be4cddc98db66c1125fe1d57d563ff03313af4000e0624e9
```

Запустите из этой папки:

```sh
python3 tools/repack-apk.py ChaMi-Android.apk build/libv2ray.aar build/unsigned.apk
```

Затем выполните [выравнивание и подпись APK](../0.2.6/README.md#перепакуйте-apk-и-подпишите-своим-ключом) по командам, начиная с настройки `bt`. Используйте тестовое устройство или эмулятор без официальной версии ChaMi VPN.
