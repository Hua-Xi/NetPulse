//go:build windows

package netcard

import (
	"context"
	"crypto/sha256"
	"fmt"
	"netpulse/internal/datadir"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func Notify(ctx context.Context, message string, toast, sound bool) error {
	if sound {
		p := syscall.NewLazyDLL("user32.dll").NewProc("MessageBeep")
		if p.Find() == nil {
			p.Call(0x40)
		}
	}
	if !toast {
		return nil
	}
	// Portable installations use a transient tray icon and do not register a Start Menu shortcut.
	if datadir.Current().Portable {
		return powerShell(ctx, portableBalloon, map[string]string{"message": message}, nil, 8*time.Second)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(exe))
	id := fmt.Sprintf("NetPulse.Diagnostics.%x", sum[:6])
	programs := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
	payload := map[string]string{"exe": exe, "appId": id, "link": filepath.Join(programs, id+".lnk"), "message": message}
	return powerShell(ctx, toastScript, payload, nil, 6*time.Second)
}

const toastScript = `
$p=[Console]::In.ReadToEnd()|ConvertFrom-Json
if(-not (Test-Path -LiteralPath $p.link)){
 Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.ComTypes;
using System.IO;
[ComImport, Guid("886d8eeb-8cf2-4446-8d02-cdba1dbdcf99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface NPPropertyStore {
 uint GetCount();
 void GetAt(uint i, out NPKey key);
 void GetValue(ref NPKey key, out NPVariant value);
 void SetValue(ref NPKey key, ref NPVariant value);
 void Commit();
}
[StructLayout(LayoutKind.Sequential, Pack=4)] public struct NPKey { public Guid format; public uint id; }
[StructLayout(LayoutKind.Explicit, Size=24)] public struct NPVariant {
 [FieldOffset(0)] public ushort type;
 [FieldOffset(8)] public IntPtr text;
}
public static class NetPulseShortcut {
 public static void Register(string path, string id) {
  var link=Activator.CreateInstance(Type.GetTypeFromCLSID(new Guid("00021401-0000-0000-C000-000000000046")));
  var file=(IPersistFile)link;
  file.Load(path,2);
  var key=new NPKey { format=new Guid("9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3"), id=5 };
  var v=new NPVariant {type=31, text=Marshal.StringToCoTaskMemUni(id)};
  try {
   var store=(NPPropertyStore)link;
   store.SetValue(ref key,ref v);
   store.Commit();
   file.Save(path,true);
  } finally {Marshal.FreeCoTaskMem(v.text);Marshal.FinalReleaseComObject(link);}
 }
}
'@
 $shell=New-Object -ComObject WScript.Shell
 $folder=Split-Path -Parent $p.link
 [IO.Directory]::CreateDirectory($folder)|Out-Null
 $pending=Join-Path $folder ([Guid]::NewGuid().ToString()+'.lnk')
 try {
  $shortcut=$shell.CreateShortcut($pending);$shortcut.TargetPath=$p.exe;$shortcut.Description='NetPulse 网络诊断与本地告警';$shortcut.Save()
  [NetPulseShortcut]::Register($pending,$p.appId)
  if(-not (Test-Path -LiteralPath $p.link)){[IO.File]::Move($pending,$p.link)}
 } finally { if(Test-Path -LiteralPath $pending){Remove-Item -LiteralPath $pending} }
}
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType=WindowsRuntime]|Out-Null
[Windows.UI.Notifications.ToastNotification, Windows.UI.Notifications, ContentType=WindowsRuntime]|Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType=WindowsRuntime]|Out-Null
$text=[Security.SecurityElement]::Escape([string]$p.message)
$doc=New-Object Windows.Data.Xml.Dom.XmlDocument
$doc.LoadXml('<toast><visual><binding template="ToastGeneric"><text>NetPulse 网脉</text><text>'+$text+'</text></binding></visual><audio silent="true"/></toast>')
$notice=[Windows.UI.Notifications.ToastNotification]::new($doc)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier([string]$p.appId).Show($notice)
`

const portableBalloon = `
$p=[Console]::In.ReadToEnd()|ConvertFrom-Json
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$icon=New-Object System.Windows.Forms.NotifyIcon
try {
 $icon.Icon=[Drawing.SystemIcons]::Information
 $icon.Visible=$true
 $icon.ShowBalloonTip(3000,'NetPulse 网脉',[string]$p.message,[Windows.Forms.ToolTipIcon]::Info)
 Start-Sleep -Milliseconds 3200
} finally { $icon.Visible=$false; $icon.Dispose() }
`
