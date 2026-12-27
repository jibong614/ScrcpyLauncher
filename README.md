<div align="center">

<img src="docs/icon.png" width="72" alt="">

# ScrcpyLauncher

**안드로이드 화면을 PC에서 보고, 키보드와 마우스로 조작하는 scrcpy 실행기**

[![version](https://img.shields.io/badge/version-1.0.1-3566ef)](../../releases/latest)
![platform](https://img.shields.io/badge/Windows-x64-0b1730)
![scrcpy](https://img.shields.io/badge/scrcpy-5.2-1fae86)
![go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)

[다운로드](../../releases/latest) · [설치 순서](#설치-순서) · [휴대폰 연결](#휴대폰-연결) · [키매핑](#키매핑) · [툴바](#툴바) · [자세한 설명서](README.txt)

<img src="docs/mirroring.png" alt="미러링 창 위에 키 표시가 나오고 옆에 툴바가 붙은 모습">

<sub>게임 화면은 설명을 위해 그린 예시입니다.</sub>

</div>

## 주요 기능

| | |
|---|---|
| **유선 · 무선 연결** | 스위치 하나로 USB와 Wi-Fi를 전환합니다. 무선 주소는 USB로 연결된 폰에서 가져올 수 있습니다. |
| **키매핑** | 폰 화면을 불러와 버튼 위치를 클릭하면 키가 배치됩니다. |
| **키 표시** | 배치한 키를 미러링 창 위에 반투명하게 보여 줍니다. 투명도를 조절할 수 있습니다. |
| **휠 확대 · 축소** | 마우스 휠을 두 손가락 확대/축소 동작으로 바꿉니다. |
| **툴바** | 뒤로, 홈, 볼륨, 회전, 스크린샷 등을 미러링 창 옆에서 바로 누릅니다. |
| **상태 표시** | FPS, 배터리 잔량, 온도, 발열 단계를 툴바에 표시합니다. |

## 설치 순서

**1. scrcpy 다운로드**
[scrcpy 5.2 공식 다운로드 페이지](https://github.com/Genymobile/scrcpy/releases/tag/v5.2)의 Assets에서 Windows 64비트용 **`scrcpy-win64-v5.2.zip`** 을 받습니다.

**2. 압축 해제**
원하는 설치 경로에 압축을 풉니다. 예: `C:\scrcpy-win64-v5.2`

**3. 실행기 넣기**
[Releases](../../releases/latest)에서 **`ScrcpyLauncher_v1.0.1.exe`** 를 받아 압축을 푼 폴더에 넣습니다. `scrcpy.exe`와 같은 위치여야 합니다.

```text
C:\scrcpy-win64-v5.2
├─ adb.exe
├─ scrcpy.exe
├─ ScrcpyLauncher_v1.0.1.exe   ← 여기에 넣기
└─ (나머지 scrcpy 파일은 그대로)
```

**4. 실행**
`ScrcpyLauncher_v1.0.1.exe`를 더블클릭합니다.

> [!NOTE]
> - 이 실행기는 Windows 64비트 전용입니다. macOS와 Linux에서는 실행되지 않습니다.
> - 창이 열리지 않으면 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)을 설치하세요.
> - scrcpy를 찾지 못하면 연결 탭의 **찾아보기**로 `scrcpy.exe`를 지정하세요.

## 휴대폰 연결

1. 휴대폰의 개발자 옵션에서 **USB 디버깅**을 켜고 케이블을 연결합니다.
2. 실행기에서 **휴대폰 연결**을 누릅니다. 폰에 디버깅 허용 창이 뜨면 허용하세요.

<img src="docs/connect-usb.png" alt="유선 USB 연결 화면">

### 무선으로 연결하기

PC와 휴대폰이 같은 Wi-Fi에 있어야 합니다.

- **USB를 한 번 쓸 수 있을 때:** 케이블을 꽂고 **USB 폰에서 주소 가져오기**를 누른 뒤, 케이블을 빼고 연결합니다. 폰을 재부팅하면 다시 해야 합니다.
- **USB 없이:** Android 11 이상은 **무선 디버깅**의 페어링 코드로 등록할 수 있습니다.

> [!WARNING]
> 주소 가져오기는 휴대폰의 5555 포트를 재부팅할 때까지 열어 둡니다. 공용 Wi-Fi에서는 사용하지 마세요.

<img src="docs/connect-wifi.png" alt="무선 Wi-Fi 연결 화면">

## 키매핑

<img src="docs/keymap.png" alt="키 배치 편집 화면">

1. 휴대폰에서 게임을 켜고 조작 버튼이 보이게 둡니다.
2. **키매핑** 탭에서 **화면 불러오기**를 누릅니다.
3. 이동 스틱과 버튼 위치를 차례로 클릭합니다. 다음 키가 자동으로 선택됩니다.

| 동작 | 방법 |
|---|---|
| 위치 옮기기 | 핀을 끌기, 또는 방향키 (`Shift`를 함께 누르면 크게 이동) |
| 위치 지우기 | `Delete` |
| 키 바꾸기 | 키 모양 버튼을 누른 뒤 새 키 입력 |
| 키매핑 · 휠 일시정지 | `F9` |

> [!TIP]
> 키매핑은 터치 하나로 동작합니다. 이동, 스킬, 휠은 동시에 쓸 수 없습니다.

## 툴바

미러링 창을 선택하면 옆에 나타납니다. 위에서부터 순서대로입니다.

| 순서 | 버튼 | 설명 |
|:-:|---|---|
| 1 | 접기 / 펼치기 | |
| 2–5 | 뒤로 · 홈 · 최근 앱 · 메뉴 | |
| 6–8 | 볼륨 올리기 · 내리기 · 음소거 | |
| 9 | 전원 | 휴대폰이 잠길 수 있습니다 |
| 10 | 폰 화면 끄기 / 켜기 | 미러링은 유지됩니다 |
| 11 | 화면 회전 | 앱이 방향을 고정하면 돌릴 수 없습니다 |
| 12–13 | 키매핑 · 휠 확대/축소 | 현재 연결에만 적용됩니다 |
| 14 | 스크린샷 | `사진\Flip` 폴더에 PNG로 저장합니다 |
| 15–16 | 전체 화면 · 실행기 열기 | |
| 17 | 일시정지 | `F9`와 같습니다 |
| 18 | 키 표시 | |

화면 회전은 휴대폰의 자동 회전을 잠시 끄고, 미러링을 종료하면 다시 켭니다. 케이블이 빠지는 등 연결이 끊긴 채 종료되면 휴대폰에서 직접 켜세요.

## 직접 빌드하기

Go 1.24 이상이 필요합니다. 테스트를 실행한 뒤 exe를 만듭니다.

```powershell
.\build.cmd
```

## 설정과 라이선스

- 설정과 로그는 `%APPDATA%\ScrcpyLauncher`에 저장됩니다.
- 이 저장소에는 scrcpy와 adb가 들어 있지 않습니다. [scrcpy](https://github.com/Genymobile/scrcpy)는 Genymobile의 프로젝트이며, 이 실행기는 비공식 도구입니다.
- 사용한 라이브러리의 라이선스는 [NOTICE.txt](NOTICE.txt)에 있습니다.
