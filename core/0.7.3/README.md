# Go-обвязка ChaMi VPN для Android 0.7.3 и 0.8.0–0.8.2

Здесь собраны исходники Go-обвязки, скрипты сборки `libgojni.so` и инструкция по перепаковке APK.

Обвязка основана на [AndroidLibXrayLite, коммит `2ffe5f794a32b`](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959). ChaMi VPN изменил набор доступных Android-методов, запуск и остановку ядра и обработку файлов геоданных. [LGPL‑3.0](android/native/LICENSE) · [GPL‑3.0](../../licenses/GPL-3.0.txt) · [Уведомления о сторонних компонентах](THIRD_PARTY_NOTICES.md)

Версии Xray, Go и инструментов привязки зафиксированы в [go.mod](android/native/go.mod) и [go.sum](android/native/go.sum). Исходники ядра доступны в форке ChaMi на коммите [`ef39934e3a31`](https://github.com/chami-vpn/chami-core/tree/ef39934e3a318d451e0231639c5af915e144bfc4).

[Все версии](../README.md) · [Скрипты сборки](tools/) · [Уведомления Go](Go-dependency-notices.txt)

## Соберите библиотеку

Нужны Python 3.9 или новее, JDK с `java` и `keytool`, Go с поддержкой выбора инструментальной цепочки, Android SDK, NDK **30.0.16248370**, SDK Build Tools **36.0.0** и Platform Tools. Команды ниже предназначены для оболочки Bash или Zsh. Установите компоненты SDK через SDK Manager и задайте `ANDROID_HOME` и `JAVA_HOME`. Укажите в `PATH` каталоги с `go` и командами JDK.

Клонируйте репозиторий и перейдите в эту папку.

```sh
git clone https://github.com/chami-vpn/chami-android.git
cd chami-android/core/0.7.3
```

Внесите нужные изменения в `android/native/`. Сохраните сигнатуры экспортируемых вызовов Go, чтобы новая библиотека подошла к существующему коду в APK. Затем запустите скрипт.

```sh
python3 tools/build-android-core.py build
```

Он собирает `build/libv2ray.aar` с `libgojni.so` для ARMv7, ARM64, x86 и x86‑64. При первой сборке скрипт загружает зависимости и проверяет их контрольные суммы. В AAR входят базы маршрутизации из [выпуска 202612102204](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202612102204).

## Перепакуйте APK и подпишите своим ключом

Скачайте `ChaMi-Android.apk` нужной версии в текущую папку и сверьте SHA-256 файла со значением в таблице.

| APK | SHA-256 |
| --- | --- |
| [0.8.2](https://github.com/chami-vpn/chami-android/releases/download/v0.8.2/ChaMi-Android.apk) | `bb9e7cff2177ed76ee575cf41baaae32f211a8456f78da7b433c0fb4e02702e4` |
| [0.8.1](https://github.com/chami-vpn/chami-android/releases/download/v0.8.1/ChaMi-Android.apk) | `31ba6fa9c3f061b5f2687a51230b100915faa54602598b6ac23ab124d23f16ae` |
| [0.8.0](https://github.com/chami-vpn/chami-android/releases/download/v0.8.0/ChaMi-Android.apk) | `dba33a9601ec24e16d73a62a8346ffca60892214d86f7b08df12fdd3069ae11a` |
| [0.7.3](https://github.com/chami-vpn/chami-android/releases/download/v0.7.3/ChaMi-Android.apk) | `b2dda4d61bd963df939645a9b782e3b087faa9fa19e6c9e82d7626be1a1a8208` |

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
