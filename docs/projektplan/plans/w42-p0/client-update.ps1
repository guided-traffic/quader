# client-update.ps1 -Do scan|download|install [-Only text in the title]   writes C:\w42\wua.log (the folder C:\w42 must exist)
# ServerSelection=1 names the managed server; without it the policies alone decide, which W-42 P0 did not test.
param([string]$Do='scan',[string]$Only='')
function L($m){ "$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss.fff') $m" | Out-File C:\w42\wua.log -Append -Encoding ascii }
try {
 L "== $Do only='$Only'"
 $v=Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'; L "build $($v.CurrentBuild).$($v.UBR)"
 $s=New-Object -ComObject Microsoft.Update.Session; $s.ClientApplicationID="w42-$Do"
 $q=$s.CreateUpdateSearcher(); $q.ServerSelection=1
 $r=$q.Search("IsInstalled=0"); L "search result $($r.ResultCode) updates $($r.Updates.Count) warnings $($r.Warnings.Count)"
 $c=New-Object -ComObject Microsoft.Update.UpdateColl
 foreach($u in $r.Updates){ L ("offer "+$u.Identity.UpdateID+" r"+$u.Identity.RevisionNumber+" | "+$u.Title+" | max "+$u.MaxDownloadSize+" | downloaded "+$u.IsDownloaded)
   if($Do -ne 'scan' -and $u.Title -like "*$Only*"){ if(!$u.EulaAccepted){$u.AcceptEula()}; [void]$c.Add($u) } }
 if($Do -ne 'scan' -and $c.Count){
  $d=$s.CreateUpdateDownloader(); $d.Updates=$c; $t=Get-Date; $x=$d.Download()
  L ("download result {0} hr 0x{1:x8} in {2:n0}s" -f $x.ResultCode,$x.HResult,((Get-Date)-$t).TotalSeconds)
  for($i=0;$i -lt $c.Count;$i++){ $y=$x.GetUpdateResult($i); L ("  {0} result {1} hr 0x{2:x8}" -f $c.Item($i).Title,$y.ResultCode,$y.HResult) }
  if($Do -eq 'install'){
   $n=$s.CreateUpdateInstaller(); $n.Updates=$c; $t=Get-Date; $x=$n.Install()
   L ("install result {0} hr 0x{1:x8} reboot {2} in {3:n0}s" -f $x.ResultCode,$x.HResult,$x.RebootRequired,((Get-Date)-$t).TotalSeconds)
   for($i=0;$i -lt $c.Count;$i++){ $y=$x.GetUpdateResult($i); L ("  {0} result {1} hr 0x{2:x8}" -f $c.Item($i).Title,$y.ResultCode,$y.HResult) }
  } }
} catch { L ("FAILED "+$_.Exception.Message+(" hr 0x{0:x8}" -f $_.Exception.HResult)) }
L "== end $Do"
