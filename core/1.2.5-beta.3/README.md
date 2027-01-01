# Go-обвязка ядра ChaMi для Android 1.2.5-beta.3

Эта папка содержит исходники Go-обвязки, из которой собрана `libgojni.so` для Android **1.2.5-beta.3**, и скрипты для сборки библиотеки и повторной упаковки APK.

Обвязка основана на [AndroidLibXrayLite, коммит `2ffe5f794a32b`](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959). ChaMi изменил набор доступных Android-методов, запуск и остановку ядра и обработку файлов геоданных. [LGPL‑3.0](android/native/LICENSE) · [GPL‑3.0](../../licenses/GPL-3.0.txt) · [Уведомления о сторонних компонентах для 1.2.5-beta.3](THIRD_PARTY_NOTICES.md)

В этой сборке используется официальный [Xray-core v26.12.31](https://github.com/XTLS/Xray-core/tree/b1ed35bdafa1625a8764fe8df95009fc66df0841). Версии и контрольные суммы зависимостей указаны в [go.mod](android/native/go.mod) и [go.sum](android/native/go.sum).

[Релиз 1.2.5-beta.3](https://github.com/chami-vpn/chami-android/releases/tag/v1.2.5-beta.3) · [Скрипты сборки](tools/) · [Уведомления Go](Go-dependency-notices.txt)

## Маршрутизация UDP

Для входа TUN в Android используется [адаптер UDP](android/native/tun_udp.go). Он учитывает адрес и порт назначения каждой датаграммы, даже когда несколько адресатов используют один сокет. Это позволяет применять разные правила маршрутизации к таким пакетам. Для TCP и других входов сохраняется штатный диспетчер Xray. Официальное ядро используется без форка.

## Соберите библиотеку

Нужны Python 3.9 или новее, JDK с `java` и `keytool`, Go с поддержкой выбора инструментальной цепочки, Android SDK, NDK **30.0.16248370**, SDK Build Tools **36.0.0** и Platform Tools. Команды ниже предназначены для оболочки Bash или Zsh. Установите компоненты SDK через SDK Manager и задайте `ANDROID_HOME` и `JAVA_HOME`. Укажите в `PATH` каталоги с `go` и командами JDK.

Клонируйте репозиторий и перейдите в эту папку.

```sh
git clone --branch v1.2.5-beta.3 --depth 1 https://github.com/chami-vpn/chami-android.git
cd chami-android/core/1.2.5-beta.3
```

Внесите нужные изменения в `android/native/`. Сохраните сигнатуры экспортируемых вызовов Go, чтобы новая библиотека подошла к существующему коду в APK. Затем запустите скрипт.

```sh
python3 tools/build-android-core.py build
```

Скрипт собирает `build/libv2ray.aar` с `libgojni.so` для ARMv7, ARM64, x86 и x86‑64. При первой сборке скрипт загружает зависимости и проверяет их контрольные суммы. При сборке временная копия gomobile использует относительный путь к обвязке. Это исключает абсолютный путь к локальному каталогу из метаданных Go. В AAR входят базы маршрутизации из [выпуска 202612252203](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202612252203).

## Перепакуйте APK и подпишите своим ключом

При запуске копии, подписанной собственным ключом, приложение покажет экран «Неофициальная версия» и заблокирует подключение. Для использования VPN установите официальный APK.

Скачайте [исходный APK Android 1.2.5-beta.3](https://github.com/chami-vpn/chami-android/releases/download/v1.2.5-beta.3/ChaMi-Android.apk) и поместите его в текущую папку. Его SHA‑256 указан ниже.

```text
6ff918f31cc2037cfcb02fa093b7ea9fa72f380ad425a08872b25c86aada9d2a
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

Ключ нужен один раз. При последующих сборках можно подписывать тем же `local-test.jks`. Используйте тестовый эмулятор или устройство без официального ChaMi. Android требует совпадения подписей для обновления установленного приложения с тем же именем пакета. Для установки тестовой сборки выполните команду ниже.

```sh
"$ANDROID_HOME/platform-tools/adb" install build/ChaMi-Android-local.apk
```
