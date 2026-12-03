# Targeted Windows UI regression, isolated asInvoker preview only.
# Loads its own visual window offscreen. Never manipulates an installed service
# or another user's window. Uses synthetic input; never outputs field values.
# Run explicitly with -STA and a trusted directory built by the preview builder.
param([Parameter(Mandatory=$true)][string]$Directory)
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)
Add-Type -AssemblyName PresentationFramework,PresentationCore,WindowsBase,System.Xaml,UIAutomationProvider,UIAutomationTypes
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class PreviewHitProbe {
 [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr hwnd,int message,IntPtr wParam,IntPtr lParam);
 [DllImport("user32.dll")] public static extern int GetWindowLong(IntPtr hwnd,int index);
}
'@
$base=(Resolve-Path $Directory).Path
[void][Reflection.Assembly]::LoadFrom((Join-Path $base 'Wpf.Ui.Abstractions.dll'))
$ui=[Reflection.Assembly]::LoadFrom((Join-Path $base 'Wpf.Ui.dll'))
$assembly=[Reflection.Assembly]::LoadFrom((Join-Path $base 'CRMF-Previa-Instalador.exe'))
$app=New-Object System.Windows.Application
$app.ShutdownMode=[System.Windows.ShutdownMode]::OnExplicitShutdown
$theme=New-Object Wpf.Ui.Markup.ThemesDictionary
$theme.Theme=[Wpf.Ui.Appearance.ApplicationTheme]::Light
$app.Resources.MergedDictionaries.Add($theme)
$app.Resources.MergedDictionaries.Add((New-Object Wpf.Ui.Markup.ControlsDictionary))
$type=$assembly.GetType('CRMF.JourneyPreview.PreviewWindow',$true)
$flags=[Reflection.BindingFlags]'Instance,NonPublic,Public'
$window=[Activator]::CreateInstance($type,$flags,$null,@($true),$null)
$window.WindowStartupLocation=[System.Windows.WindowStartupLocation]::Manual
$window.Left=-20000; $window.Top=-20000; $window.ShowInTaskbar=$false; $window.ShowActivated=$false
$window.Show()
$type.GetMethod('ShowScene',$flags).Invoke($window,@([int]22)) | Out-Null
$window.UpdateLayout()
$chrome=[System.Windows.Shell.WindowChrome]::GetWindowChrome($window)
$captionBefore=$chrome.CaptionHeight
$window.Dispatcher.Invoke([System.Windows.Threading.DispatcherPriority]::Render,[Action]{})
$point=$window.PointToScreen((New-Object System.Windows.Point(300,18)))
$packed=(([long][int]$point.Y -band 65535) -shl 16) -bor ([long][int]$point.X -band 65535)
if($packed -gt [int]::MaxValue) { $packed-=4294967296 }
$hwnd=(New-Object System.Windows.Interop.WindowInteropHelper($window)).Handle
$hit=[PreviewHitProbe]::SendMessage($hwnd,0x84,[IntPtr]::Zero,[IntPtr]$packed).ToInt32()
function Find-Fields([System.Windows.DependencyObject]$node) {
 if($node -is [System.Windows.Controls.TextBox]) { [pscustomobject]@{name=[System.Windows.Automation.AutomationProperties]::GetName($node); read_only=$node.IsReadOnly} }
 if($node -is [System.Windows.Controls.PasswordBox]) { [pscustomobject]@{name=[System.Windows.Automation.AutomationProperties]::GetName($node); read_only=$false; password_box=$true} }
 for($i=0;$i -lt [System.Windows.Media.VisualTreeHelper]::GetChildrenCount($node);$i++) { Find-Fields ([System.Windows.Media.VisualTreeHelper]::GetChild($node,$i)) }
}
$fields=@(Find-Fields $window)
$storeLocked=@($fields | Where-Object { $_.name -eq 'Loja/filial no ERP' -and $_.read_only }).Count -eq 1
function Find-Inputs([System.Windows.DependencyObject]$node) {
 if($node -is [System.Windows.Controls.TextBox]) { $node }
 for($i=0;$i -lt [System.Windows.Media.VisualTreeHelper]::GetChildrenCount($node);$i++) { Find-Inputs ([System.Windows.Media.VisualTreeHelper]::GetChild($node,$i)) }
}
function Hit-At([double]$x,[double]$y) {
 $p=$window.PointToScreen((New-Object System.Windows.Point($x,$y)))
 $packed=(([long][int]$p.Y -band 65535) -shl 16) -bor ([long][int]$p.X -band 65535)
 if($packed -gt [int]::MaxValue) { $packed-=4294967296 }
 [PreviewHitProbe]::SendMessage($hwnd,0x84,[IntPtr]::Zero,[IntPtr]$packed).ToInt32()
}
$buttonsExcluded=(Hit-At ($window.ActualWidth-22) 18) -eq 1
$bodyExcluded=(Hit-At 300 100) -eq 1
$synthetic=@{'Servidor'='127.0.0.2';'Porta'='3307';'Banco'='banco_demo';'Senha'='somente-demonstracao'}
# ASCII source also works in Windows PowerShell 5 without an encoding override.
$synthetic[('Usu'+[char]0xE1+'rio')]='usuario_demo'
$expected=@($fields | Where-Object { $synthetic.ContainsKey($_.name) })
$editing=$expected.Count -eq 5 -and @($expected | Where-Object { $_.read_only }).Count -eq 0
$passwordMasked=$false
foreach($control in @(Find-Inputs $window)) {
 $name=[System.Windows.Automation.AutomationProperties]::GetName($control)
 if(!$synthetic.ContainsKey($name)) { continue }
 try {
  $peer=[System.Windows.Automation.Peers.UIElementAutomationPeer]::CreatePeerForElement($control)
  $provider=$peer.GetPattern([System.Windows.Automation.Peers.PatternInterface]::Value)
  ([System.Windows.Automation.Provider.IValueProvider]$provider).SetValue($synthetic[$name])
  if($name -eq 'Senha') { $passwordMasked=($control.Password -eq $synthetic[$name] -and $control.Text -ne $synthetic[$name] -and !$control.IsPasswordRevealed) }
  elseif($control.Text -ne $synthetic[$name]) { $editing=$false }
 } catch { $editing=$false }
}
$retained=$true
foreach($scene in @(23,26,28,22)) { $type.GetMethod('ShowScene',$flags).Invoke($window,@([int]$scene)) | Out-Null; $window.UpdateLayout() }
foreach($control in @(Find-Inputs $window)) {
 $name=[System.Windows.Automation.AutomationProperties]::GetName($control)
 if(!$synthetic.ContainsKey($name)) { continue }
 if($name -eq 'Senha') { if($control.Password -ne $synthetic[$name]) { $retained=$false } }
 elseif($control.Text -ne $synthetic[$name]) { $retained=$false }
}
$captionAfter=(Hit-At 300 18) -eq 2
function Find-Buttons([System.Windows.DependencyObject]$node) {
 if($node -is [System.Windows.Controls.Button]) { $node }
 for($i=0;$i -lt [System.Windows.Media.VisualTreeHelper]::GetChildrenCount($node);$i++) { Find-Buttons ([System.Windows.Media.VisualTreeHelper]::GetChild($node,$i)) }
}
function Is-ButtonUnclipped([System.Windows.Controls.Button]$button) {
 $bounds=New-Object System.Windows.Rect(0,0,$button.ActualWidth,$button.ActualHeight)
 $ancestor=$button
 while($ancestor -is [System.Windows.Media.Visual]) {
  $clip=[System.Windows.Media.VisualTreeHelper]::GetClip($ancestor)
  if($clip) {
   $atAncestor=$button.TransformToAncestor($ancestor).TransformBounds($bounds)
   $allowed=$clip.Bounds; $allowed.Inflate(0.1,0.1)
   if(!$allowed.Contains($atAncestor)) { return $false }
  }
  $ancestor=[System.Windows.Media.VisualTreeHelper]::GetParent($ancestor)
 }
 return $true
}
$footerUnclipped=$true; $onlyClose=$true; $checkedFooterButtons=0
foreach($scene in @(1,11,22,26,33,34,37)) {
 $type.GetMethod('ShowScene',$flags).Invoke($window,@([int]$scene)) | Out-Null; $window.UpdateLayout()
 $window.Dispatcher.Invoke([System.Windows.Threading.DispatcherPriority]::Render,[Action]{})
 foreach($button in @(Find-Buttons $window)) {
  $position=$button.TranslatePoint((New-Object System.Windows.Point(0,0)),$window)
  if($position.Y -lt 36 -and [string]$button.Content -ne [string][char]0xD7) { $onlyClose=$false }
  if($position.Y -gt $window.ActualHeight-80) {
   $checkedFooterButtons++
   if(!(Is-ButtonUnclipped $button)) { $footerUnclipped=$false }
  }
 }
}
# Inspect actual HWND styles, not an optional/custom UI Automation Window peer.
$style=[PreviewHitProbe]::GetWindowLong($hwnd,-16)
$canMinimize=($style -band 0x20000) -ne 0
$canMaximize=($style -band 0x10000) -ne 0
$noMinMax=!$canMinimize -and !$canMaximize
$window.Close()
$result=[ordered]@{caption_hit=$hit; expected_caption_hit=2; caption_height_before=$captionBefore; caption_height_after=$chrome.CaptionHeight; buttons_excluded_from_drag=$buttonsExcluded; body_excluded_from_drag=$bodyExcluded; caption_after_rebind=$captionAfter; fields=$fields; editing_through_automation_provider=$editing; password_masked=$passwordMasked; values_retained_across_rebind=$retained; store_remains_read_only=$storeLocked; footer_buttons_unclipped=$footerUnclipped; checked_footer_buttons=$checkedFooterButtons; titlebar_only_close=$onlyClose; minimize_maximize_disabled=$noMinMax; native_minimizable=$canMinimize; native_maximizable=$canMaximize; resize_mode=[string]$window.ResizeMode; synthetic_inputs_only=$true; input_values_logged=$false}
$result | ConvertTo-Json -Depth 6
if($hit -ne 2 -or !$buttonsExcluded -or !$bodyExcluded -or !$captionAfter -or !$editing -or !$retained -or !$passwordMasked -or !$storeLocked -or !$footerUnclipped -or $checkedFooterButtons -lt 10 -or !$onlyClose -or !$noMinMax) { exit 1 }
