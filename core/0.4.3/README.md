# Go-обвязка ядра ChaMi VPN для Android 0.4.3

Эта папка содержит исходники Go-обвязки, из которой собрана `libgojni.so` для Android **0.4.3**, и скрипты для сборки библиотеки и повторной упаковки APK.

Обвязка основана на [AndroidLibXrayLite, коммит `2ffe5f794a32b`](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959). ChaMi VPN изменил набор доступных Android-методов, запуск и остановку ядра и обработку файлов геоданных. [LGPL‑3.0](android/native/LICENSE) · [GPL‑3.0](../../licenses/GPL-3.0.txt) · [Уведомления о сторонних компонентах для 0.4.3](THIRD_PARTY_NOTICES.md)

Версии Xray, Go и инструментов привязки зафиксированы в [go.mod](android/native/go.mod) и [go.sum](android/native/go.sum). Исходники ядра доступны в форке ChaMi на коммите [`964e5f5b457e`](https://github.com/chami-vpn/chami-core/tree/964e5f5b457e4e2f36b470a7f753cec6acd706a6).

[Релиз 0.4.3](https://github.com/chami-vpn/chami-android/releases/tag/v0.4.3) · [Скрипты сборки](tools/) · [Уведомления Go](Go-dependency-notices.txt)

## Соберите библиотеку

Нужны Python 3.9 или новее, JDK с `java` и `keytool`, Go с поддержкой выбора инструментальной цепочки, Android SDK, NDK **30.0.16248370**, SDK Build Tools **36.0.0** и Platform Tools. Команды ниже предназначены для оболочки Bash или Zsh. Установите компоненты SDK через SDK Manager и задайте `ANDROID_HOME` и `JAVA_HOME`. Укажите в `PATH` каталоги с `go` и командами JDK.

Клонируйте репозиторий и перейдите в эту папку.

```sh
git clone https://github.com/chami-vpn/chami-android.git
cd chami-android/core/0.4.3
```

Внесите нужные изменения в `android/native/`. Сохраните сигнатуры экспортируемых вызовов Go, чтобы новая библиотека подошла к существующему коду в APK. Затем запустите скрипт.

```sh
python3 tools/build-android-core.py build
```

Он собирает `build/libv2ray.aar` с `libgojni.so` для ARMv7, ARM64, x86 и x86‑64. При первой сборке скрипт загружает зависимости и проверяет их контрольные суммы. В AAR входят базы маршрутизации из [выпуска 202611222203](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202611222203).

## Перепакуйте APK и подпишите своим ключом

Скачайте [исходный APK Android 0.4.3](https://github.com/chami-vpn/chami-android/releases/download/v0.4.3/ChaMi-Android.apk) и поместите его в текущую папку. Его SHA‑256 указан ниже.

```text
226d9b659c32a511b69297c3b2c5530b56af883a94d8437b41621f1e1f856e0f
```

Скрипт создаёт отдельный APK, заменяет в нём `libgojni.so` для архитектур исходного APK и удаляет старую подпись. Готовые DEX-файлы, ресурсы и базы маршрутизации берутся из исходного APK.

```sh
python3 tools/repack-apk.py ChaMi-Android.apk build/libv2ray.aar build/unsigned.apk

bt="$ANDROID_HOME/build-tools/36.0.0"
"$bt/zipalign" -P 16 -f 4 build/unsigned.apk build/aligned.apk

keytool -genkeypair -keystore local-test.jks -alias local-test \
  -keyalg RSA -keysize 2048 -validity 3650 -dname "CN=Local ChaMi Test"
"$bt/apksigner" sign --ks local-test.jks --ks-key-alias local-test \
  --out build/ChaMi-Android-local.apk build/aligned.apk
"$bt/apksigner" verify --verbose build/ChaMi-Android-local.apk
```

Ключ нужен один раз. При последующих сборках можно подписывать тем же `local-test.jks`. Используйте тестовый эмулятор или устройство без официального ChaMi VPN. Android требует совпадения подписей для обновления установленного приложения с тем же именем пакета. Для установки тестовой сборки выполните команду ниже.

```sh
"$ANDROID_HOME/platform-tools/adb" install build/ChaMi-Android-local.apk
```
