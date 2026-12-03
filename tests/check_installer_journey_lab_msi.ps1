param([Parameter(Mandatory=$true)][string]$Path,[Parameter(Mandatory=$true)][string]$UpgradeCode)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
# READ ONLY Windows Installer tables. No installer session/effect/control APIs.
$installer=$null;$db=$null;$views=New-Object 'System.Collections.Generic.List[object]'
function Rows([string]$sql,[int]$columns){
 $v=$db.OpenView($sql);[void]$views.Add($v);[void]$v.Execute();$out=New-Object 'System.Collections.Generic.List[object]'
 while($null -ne ($r=$v.Fetch())){try{$row=@();for($i=1;$i -le $columns;$i++){$row+=([string]$r.StringData($i))};[void]$out.Add([object]$row)}finally{[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($r)}}
 [void]$v.Close();return ,$out
}
try{
 $installer=New-Object -ComObject WindowsInstaller.Installer;$db=$installer.OpenDatabase([IO.Path]::GetFullPath($Path),0)
 $props=@{};foreach($r in (Rows 'SELECT `Property`,`Value` FROM `Property`' 2)){$props[$r[0]]=$r[1]}
 if($props['ProductName'] -cne 'CRMF LAB NAO ASSINADO Payload' -or $props['UpgradeCode'] -cne ('{'+$UpgradeCode+'}')){throw 'LAB MSI identity mismatch'}
 $directories=Rows 'SELECT `Directory`,`DefaultDir` FROM `Directory`' 2
 $target=@($directories | Where-Object {$_[0] -ceq 'JourneyCRMFDir'})
 if($target.Count -ne 1 -or $target[0][1] -cne 'CRMF-LAB'){throw 'LAB program-files namespace mismatch'}
 foreach($r in $directories){if($r[1] -ceq 'CRMF'){throw 'Production directory present'}}
 $search=Rows 'SELECT `Key` FROM `RegLocator`' 1
 if($search.Count -ne 2){throw 'LAB service catalog mismatch'}
 $actual=@($search | ForEach-Object {$_[0]} | Sort-Object)
 $expected=@('SYSTEM\CurrentControlSet\Services\CRMFLabAgent','SYSTEM\CurrentControlSet\Services\CRMFLabUpdater')
 if(($actual -join '|') -cne ($expected -join '|')){throw 'Production/unknown service locator'}
 [ordered]@{scope='LAB namespace read-only MSI table inspection';isolated_product_upgrade_directory_and_service_catalog=$true;installed=$false}|ConvertTo-Json -Compress
}finally{
 foreach($v in $views){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($v)}
 if($null -ne $db){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($db)}
 if($null -ne $installer){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($installer)}
}
