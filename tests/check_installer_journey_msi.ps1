param([Parameter(Mandatory=$true)][string]$Path)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
# Public candidate metadata ONLY. OpenDatabase mode0 is read-only; NEVER
# ConfigureProduct/InstallProduct/DoAction or any session/SCM/registry mutation.
$installer=$null;$database=$null;$views=New-Object 'System.Collections.Generic.List[object]'
function Rows([string]$sql,[int]$columns){
 $view=$database.OpenView($sql);[void]$views.Add($view);[void]$view.Execute();$rows=New-Object 'System.Collections.Generic.List[object]'
 while($null -ne ($record=$view.Fetch())){try{$values=@();for($i=1;$i -le $columns;$i++){$values+=([string]$record.StringData($i))};[void]$rows.Add([object]$values)}finally{[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($record)}}
 [void]$view.Close();return ,$rows
}
try{
 $full=[IO.Path]::GetFullPath($Path)
 if(-not [IO.File]::Exists($full) -or [IO.Path]::GetExtension($full) -cne '.msi'){throw 'Candidate MSI required'}
 $installer=New-Object -ComObject WindowsInstaller.Installer
 $database=$installer.OpenDatabase($full,0)
 $tables=Rows 'SELECT `Name` FROM `_Tables`' 1
 foreach($table in @('ServiceInstall','ServiceControl','CustomAction','Registry')){if(@($tables | Where-Object {$_[0] -ceq $table}).Count -ne 0){throw 'Unexpected effect-bearing MSI table'}}
 $files=Rows 'SELECT `File`,`FileName` FROM `File`' 2
 if($files.Count -ne 2){throw 'Closed two-file MSI required'}
 $permissions=Rows 'SELECT `LockObject`,`Table`,`SDDLText` FROM `MsiLockPermissionsEx`' 3
 if($permissions.Count -ne 2){throw 'Two native file permission rows required'}
 $seen=@{}
 foreach($row in $permissions){if($row[1] -cne 'File' -or $row[2] -cne 'O:BAG:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;AU)' -or $seen.ContainsKey($row[0])){throw 'Unexpected native file ACL'};$seen[$row[0]]=$true}
 if(-not $seen.ContainsKey('JourneyAgentExe') -or -not $seen.ContainsKey('JourneyUpdaterExe')){throw 'Unexpected permission object'}
 [ordered]@{scope='read-only candidate MSI database inspection';files=2;permission_rows=2;effects_tables_absent=$true;installed=$false}|ConvertTo-Json -Compress
}finally{
 foreach($view in $views){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($view)}
 if($null -ne $database){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($database)}
 if($null -ne $installer){[void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($installer)}
}
