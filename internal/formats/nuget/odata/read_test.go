package odata

import (
	"strconv"
	"strings"
	"testing"
)

// The documents of the PowerShell Gallery and of Chocolatey's community repository as they answered on 2026-12-18 (nuget.md
// R-NUGET-045, [V-live]): each service document whole, and the first page of FindPackagesById of Az.Accounts and of 7zip.install cut
// to three entries, every property longer than 120 characters cut to them.

const galleryService = `<?xml version="1.0" encoding="utf-8"?><service xml:base="https://www.powershellgallery.com/api/v2" xmlns="http://www.w3.org/2007/app" xmlns:atom="http://www.w3.org/2005/Atom"><workspace><atom:title type="text">Default</atom:title><collection href="Packages"><atom:title type="text">Packages</atom:title></collection></workspace></service>`

const chocolateyService = `<?xml version="1.0" encoding="utf-8" standalone="yes"?>
<service xml:base="https://community.chocolatey.org/api/v2/" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:app="http://www.w3.org/2007/app" xmlns="http://www.w3.org/2007/app">
  <workspace>
    <atom:title>Default</atom:title>
    <collection href="Packages">
      <atom:title>Packages</atom:title>
    </collection>
  </workspace>
</service>`

const galleryPage = `<?xml version="1.0" encoding="utf-8"?><feed xml:base="https://www.powershellgallery.com/api/v2" xmlns="http://www.w3.org/2005/Atom" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata" xmlns:georss="http://www.georss.org/georss" xmlns:gml="http://www.opengis.net/gml"><id>http://schemas.datacontract.org/2004/07/</id><title /><updated>2026-12-18T17:32:44Z</updated><link rel="self" href="https://www.powershellgallery.com/api/v2/Packages" /><entry><id>https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.0.0')</id><category term="NuGetGallery.OData.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" /><link rel="edit" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.0.0')" /><link rel="self" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.0.0')" /><title type="text">Az.Accounts</title><updated>2026-12-14T19:40:01Z</updated><author><name>Microsoft Corporation</name></author><content type="application/zip" src="https://www.powershellgallery.com/api/v2/package/Az.Accounts/1.0.0" /><m:properties><d:Id>Az.Accounts</d:Id><d:Version>1.0.0</d:Version><d:NormalizedVersion>1.0.0</d:NormalizedVersion><d:Authors>Microsoft Corporation</d:Authors><d:Copyright>Microsoft Corporation. All rights reserved.</d:Copyright><d:Created m:type="Edm.DateTime">2018-12-18T08:29:37.753</d:Created><d:Dependencies></d:Dependencies><d:Description>Microsoft Azure PowerShell - Accounts credential management cmdlets for Azure Resource Manager in Windows PowerShell and...</d:Description><d:DownloadCount m:type="Edm.Int32">1112710388</d:DownloadCount><d:GalleryDetailsUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.0.0</d:GalleryDetailsUrl><d:IconUrl m:null="true" /><d:IsLatestVersion m:type="Edm.Boolean">false</d:IsLatestVersion><d:IsAbsoluteLatestVersion m:type="Edm.Boolean">false</d:IsAbsoluteLatestVersion><d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease><d:Language m:null="true" /><d:LastUpdated m:type="Edm.DateTime">2026-12-14T19:40:01.313</d:LastUpdated><d:Published m:type="Edm.DateTime">2018-12-18T08:29:37.753</d:Published><d:PackageHash>WhIH0fwpcuaMpaxi3GcVTSP0kiQgCgXQeicA0unsNBtWcgOQoY84hBhGncZDU1b5SdEbmmC8yQnseT/zffPe9Q==</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm><d:PackageSize m:type="Edm.Int64">3356240</d:PackageSize><d:ProjectUrl>https://github.com/Azure/azure-powershell</d:ProjectUrl><d:ReportAbuseUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.0.0/ReportAbuse</d:ReportAbuseUrl><d:ReleaseNotes>General availability for Az.Accounts module.</d:ReleaseNotes><d:RequireLicenseAcceptance m:type="Edm.Boolean">true</d:RequireLicenseAcceptance><d:Summary m:null="true" /><d:Tags>Azure ResourceManager ARM Accounts Authentication Environment Subscription PSModule PSEdition_Core PSEdition_Desktop PSC...</d:Tags><d:Title m:null="true" /><d:VersionDownloadCount m:type="Edm.Int32">74642</d:VersionDownloadCount><d:MinClientVersion m:null="true" /><d:LastEdited m:null="true" /><d:LicenseUrl>https://aka.ms/azps-license</d:LicenseUrl><d:LicenseNames m:null="true" /><d:LicenseReportUrl m:null="true" /><d:ItemType>Module</d:ItemType><d:FileList>Az.Accounts.nuspec|Az.Accounts.psd1|Az.Accounts.psm1|Hyak.Common.dll|Microsoft.ApplicationInsights.dll|Microsoft.Azure.C...</d:FileList><d:GUID>17a2feff-488b-47f9-8729-e2cec094624c</d:GUID><d:PowerShellVersion>5.1</d:PowerShellVersion><d:PowerShellHostVersion m:null="true" /><d:DotNetFrameworkVersion>4.7.2</d:DotNetFrameworkVersion><d:CLRVersion m:null="true" /><d:ProcessorArchitecture m:null="true" /><d:CompanyName>Microsoft Corporation</d:CompanyName><d:Owners>azure-sdk</d:Owners></m:properties></entry><entry><id>https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.1.0')</id><category term="NuGetGallery.OData.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" /><link rel="edit" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.1.0')" /><link rel="self" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.1.0')" /><title type="text">Az.Accounts</title><updated>2026-12-18T11:40:01Z</updated><author><name>Microsoft Corporation</name></author><content type="application/zip" src="https://www.powershellgallery.com/api/v2/package/Az.Accounts/1.1.0" /><m:properties><d:Id>Az.Accounts</d:Id><d:Version>1.1.0</d:Version><d:NormalizedVersion>1.1.0</d:NormalizedVersion><d:Authors>Microsoft Corporation</d:Authors><d:Copyright>Microsoft Corporation. All rights reserved.</d:Copyright><d:Created m:type="Edm.DateTime">2019-01-15T18:39:24.577</d:Created><d:Dependencies></d:Dependencies><d:Description>Microsoft Azure PowerShell - Accounts credential management cmdlets for Azure Resource Manager in Windows PowerShell and...</d:Description><d:DownloadCount m:type="Edm.Int32">1112710388</d:DownloadCount><d:GalleryDetailsUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.1.0</d:GalleryDetailsUrl><d:IconUrl m:null="true" /><d:IsLatestVersion m:type="Edm.Boolean">false</d:IsLatestVersion><d:IsAbsoluteLatestVersion m:type="Edm.Boolean">false</d:IsAbsoluteLatestVersion><d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease><d:Language m:null="true" /><d:LastUpdated m:type="Edm.DateTime">2026-12-18T11:40:01.68</d:LastUpdated><d:Published m:type="Edm.DateTime">2019-01-15T18:39:24.577</d:Published><d:PackageHash>M2h/5YKR7DGkkGzdpGNVcYgOjWCOVojY8d0qQRHZDZg9ATT9yLrpQ7Awgnz/owmpZan5nBtvArNgBLp4sygsUA==</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm><d:PackageSize m:type="Edm.Int64">4128688</d:PackageSize><d:ProjectUrl>https://github.com/Azure/azure-powershell</d:ProjectUrl><d:ReportAbuseUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.1.0/ReportAbuse</d:ReportAbuseUrl><d:ReleaseNotes>* Add 'Local' Scope to Enable-AzureRmAlias</d:ReleaseNotes><d:RequireLicenseAcceptance m:type="Edm.Boolean">true</d:RequireLicenseAcceptance><d:Summary m:null="true" /><d:Tags>Azure ResourceManager ARM Accounts Authentication Environment Subscription PSModule PSEdition_Core PSEdition_Desktop PSC...</d:Tags><d:Title m:null="true" /><d:VersionDownloadCount m:type="Edm.Int32">39518</d:VersionDownloadCount><d:MinClientVersion m:null="true" /><d:LastEdited m:null="true" /><d:LicenseUrl>https://aka.ms/azps-license</d:LicenseUrl><d:LicenseNames m:null="true" /><d:LicenseReportUrl m:null="true" /><d:ItemType>Module</d:ItemType><d:FileList>Az.Accounts.nuspec|Accounts.format.ps1xml|Accounts.generated.format.ps1xml|Accounts.types.ps1xml|Az.Accounts.psd1|Az.Acc...</d:FileList><d:GUID>17a2feff-488b-47f9-8729-e2cec094624c</d:GUID><d:PowerShellVersion>5.1</d:PowerShellVersion><d:PowerShellHostVersion m:null="true" /><d:DotNetFrameworkVersion>4.7.2</d:DotNetFrameworkVersion><d:CLRVersion m:null="true" /><d:ProcessorArchitecture m:null="true" /><d:CompanyName>Microsoft Corporation</d:CompanyName><d:Owners>azure-sdk</d:Owners></m:properties></entry><entry><id>https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.2.0')</id><category term="NuGetGallery.OData.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" /><link rel="edit" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.2.0')" /><link rel="self" href="https://www.powershellgallery.com/api/v2/Packages(Id='Az.Accounts',Version='1.2.0')" /><title type="text">Az.Accounts</title><updated>2026-12-17T20:40:01Z</updated><author><name>Microsoft Corporation</name></author><content type="application/zip" src="https://www.powershellgallery.com/api/v2/package/Az.Accounts/1.2.0" /><m:properties><d:Id>Az.Accounts</d:Id><d:Version>1.2.0</d:Version><d:NormalizedVersion>1.2.0</d:NormalizedVersion><d:Authors>Microsoft Corporation</d:Authors><d:Copyright>Microsoft Corporation. All rights reserved.</d:Copyright><d:Created m:type="Edm.DateTime">2019-01-25T01:15:07.86</d:Created><d:Dependencies></d:Dependencies><d:Description>Microsoft Azure PowerShell - Accounts credential management cmdlets for Azure Resource Manager in Windows PowerShell and...</d:Description><d:DownloadCount m:type="Edm.Int32">1112710388</d:DownloadCount><d:GalleryDetailsUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.2.0</d:GalleryDetailsUrl><d:IconUrl m:null="true" /><d:IsLatestVersion m:type="Edm.Boolean">false</d:IsLatestVersion><d:IsAbsoluteLatestVersion m:type="Edm.Boolean">false</d:IsAbsoluteLatestVersion><d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease><d:Language m:null="true" /><d:LastUpdated m:type="Edm.DateTime">2026-12-17T20:40:01.11</d:LastUpdated><d:Published m:type="Edm.DateTime">2019-01-25T01:15:07.86</d:Published><d:PackageHash>8zxG5wnh0msIawS9x292apPWBU2Dp91GVik4vhhZqMDST3FQJtkUh0kxZxCjFApbvazHcXWGEyPmUkX6/MLV2w==</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm><d:PackageSize m:type="Edm.Int64">4240327</d:PackageSize><d:ProjectUrl>https://github.com/Azure/azure-powershell</d:ProjectUrl><d:ReportAbuseUrl>https://www.powershellgallery.com/packages/Az.Accounts/1.2.0/ReportAbuse</d:ReportAbuseUrl><d:ReleaseNotes>* Add interactive and username/password authentication for Windows PowerShell 5.1 only&#xD;
* Update incorrect online he...</d:ReleaseNotes><d:RequireLicenseAcceptance m:type="Edm.Boolean">true</d:RequireLicenseAcceptance><d:Summary m:null="true" /><d:Tags>Azure ResourceManager ARM Accounts Authentication Environment Subscription PSModule PSEdition_Core PSEdition_Desktop PSC...</d:Tags><d:Title m:null="true" /><d:VersionDownloadCount m:type="Edm.Int32">30430</d:VersionDownloadCount><d:MinClientVersion m:null="true" /><d:LastEdited m:null="true" /><d:LicenseUrl>https://aka.ms/azps-license</d:LicenseUrl><d:LicenseNames m:null="true" /><d:LicenseReportUrl m:null="true" /><d:ItemType>Module</d:ItemType><d:FileList>Az.Accounts.nuspec|Accounts.format.ps1xml|Accounts.generated.format.ps1xml|Accounts.types.ps1xml|Az.Accounts.psd1|Az.Acc...</d:FileList><d:GUID>17a2feff-488b-47f9-8729-e2cec094624c</d:GUID><d:PowerShellVersion>5.1</d:PowerShellVersion><d:PowerShellHostVersion m:null="true" /><d:DotNetFrameworkVersion>4.7.2</d:DotNetFrameworkVersion><d:CLRVersion m:null="true" /><d:ProcessorArchitecture m:null="true" /><d:CompanyName>Microsoft Corporation</d:CompanyName><d:Owners>azure-sdk</d:Owners></m:properties></entry><link rel="next" href="https://www.powershellgallery.com/api/v2/FindPackagesById()?id=%27Az.Accounts%27&amp;semVerLevel=2.0.0&amp;$skip=100" /></feed>`

const chocolateyPage = `<?xml version="1.0" encoding="utf-8" standalone="yes"?>
<feed xml:base="https://community.chocolatey.org/api/v2/" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata" xmlns="http://www.w3.org/2005/Atom">
  <title type="text">FindPackagesById</title>
  <id>https://community.chocolatey.org/api/v2/FindPackagesById</id>
  <updated>2026-12-18T17:14:32Z</updated>
  <link rel="self" title="FindPackagesById" href="FindPackagesById" />
  <entry>
    <id>https://community.chocolatey.org/api/v2/Packages(Id='7zip.install',Version='26.6.0')</id>
    <title type="text">7zip.install</title>
    <summary type="text">7-Zip is a file archiver with a high compression ratio.</summary>
    <updated>2026-11-07T14:00:27Z</updated>
    <author>
      <name>Igor Pavlov</name>
    </author>
    <link rel="edit-media" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.6.0')/$value" />
    <link rel="edit" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.6.0')" />
    <category term="CCR.Website.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" />
    <content type="application/zip" src="https://community.chocolatey.org/api/v2/package/7zip.install/26.6.0" />
    <m:properties xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices">
      <d:Version>26.6.0</d:Version>
      <d:Title>7-Zip (Install)</d:Title>
      <d:Description>7-Zip is a file archiver with a high compression ratio.

## Features

- High compression ratio in [7z format](http://www...</d:Description>
      <d:Tags>7zip zip archiver admin cross-platform cli foss</d:Tags>
      <d:Copyright m:null="true"></d:Copyright>
      <d:Created m:type="Edm.DateTime">2026-11-07T12:09:58.833</d:Created>
      <d:Dependencies>chocolatey-core.extension:1.3.3:</d:Dependencies>
      <d:DownloadCount m:type="Edm.Int32">0</d:DownloadCount>
      <d:VersionDownloadCount m:type="Edm.Int32">101</d:VersionDownloadCount>
      <d:GalleryDetailsUrl>https://community.chocolatey.org/packages/7zip.install/26.6.0</d:GalleryDetailsUrl>
      <d:ReportAbuseUrl>https://community.chocolatey.org/package/ReportAbuse/7zip.install/26.6.0</d:ReportAbuseUrl>
      <d:IconUrl>https://cdn.jsdelivr.net/gh/chocolatey-community/chocolatey-packages@68b91a851cee97e55c748521aa6da6211dd37c98/icons/7zip...</d:IconUrl>
      <d:IsLatestVersion m:type="Edm.Boolean">true</d:IsLatestVersion>
      <d:IsAbsoluteLatestVersion m:type="Edm.Boolean">true</d:IsAbsoluteLatestVersion>
      <d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease>
      <d:Language m:null="true"></d:Language>
      <d:Published m:type="Edm.DateTime">2026-11-07T12:09:58.833</d:Published>
      <d:LicenseUrl>http://www.7-zip.org/license.txt</d:LicenseUrl>
      <d:RequireLicenseAcceptance m:type="Edm.Boolean">false</d:RequireLicenseAcceptance>
      <d:PackageHash>V2ADI5wcBY0RG7w2qT6h0jyqoI1jdZuNhkbJjvdUZG5Dh0sar4vonTRIpf0NgssqJYGjx1cTZwySm7Mw0RFY8A==</d:PackageHash>
      <d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>
      <d:PackageSize m:type="Edm.Int64">2989913</d:PackageSize>
      <d:ProjectUrl>http://www.7-zip.org/</d:ProjectUrl>
      <d:ReleaseNotes>[Software Changelog](http://www.7-zip.org/history.txt)
[Package Changelog](https://github.com/chocolatey-community/choco...</d:ReleaseNotes>
      <d:ProjectSourceUrl></d:ProjectSourceUrl>
      <d:PackageSourceUrl>https://github.com/chocolatey-community/chocolatey-packages/tree/master/automatic/7zip.install</d:PackageSourceUrl>
      <d:DocsUrl>http://www.7-zip.org/faq.html</d:DocsUrl>
      <d:MailingListUrl>https://sourceforge.net/p/sevenzip/discussion/45797/</d:MailingListUrl>
      <d:BugTrackerUrl>https://sourceforge.net/p/sevenzip/_list/tickets?source=navbar</d:BugTrackerUrl>
      <d:IsApproved m:type="Edm.Boolean">true</d:IsApproved>
      <d:PackageStatus>Approved</d:PackageStatus>
      <d:PackageSubmittedStatus>Ready</d:PackageSubmittedStatus>
      <d:PackageTestResultUrl>https://gist.github.com/choco-bot/53a0b3c8aa4baca837435cdfed2916ba</d:PackageTestResultUrl>
      <d:PackageTestResultStatus>Passing</d:PackageTestResultStatus>
      <d:PackageTestResultStatusDate m:type="Edm.DateTime">2026-11-07T13:04:28.213</d:PackageTestResultStatusDate>
      <d:PackageValidationResultStatus>Passing</d:PackageValidationResultStatus>
      <d:PackageValidationResultDate m:type="Edm.DateTime">2026-11-07T12:43:12.803</d:PackageValidationResultDate>
      <d:PackageCleanupResultDate m:type="Edm.DateTime" m:null="true"></d:PackageCleanupResultDate>
      <d:PackageReviewedDate m:type="Edm.DateTime">2026-11-07T13:07:54.1</d:PackageReviewedDate>
      <d:PackageApprovedDate m:type="Edm.DateTime">2026-11-07T13:07:54.1</d:PackageApprovedDate>
      <d:PackageReviewer></d:PackageReviewer>
      <d:IsDownloadCacheAvailable m:type="Edm.Boolean">false</d:IsDownloadCacheAvailable>
      <d:DownloadCacheStatus>Checked</d:DownloadCacheStatus>
      <d:DownloadCacheDate m:type="Edm.DateTime">2026-11-07T14:08:52.6250727Z</d:DownloadCacheDate>
      <d:DownloadCache m:null="true"></d:DownloadCache>
      <d:PackageScanStatus>Flagged</d:PackageScanStatus>
      <d:PackageScanResultDate m:type="Edm.DateTime">2026-11-07T13:07:54.1</d:PackageScanResultDate>
      <d:PackageScanFlagResult>Note</d:PackageScanFlagResult>
    </m:properties>
  </entry><entry>
    <id>https://community.chocolatey.org/api/v2/Packages(Id='7zip.install',Version='26.5.0')</id>
    <title type="text">7zip.install</title>
    <summary type="text">7-Zip is a file archiver with a high compression ratio.</summary>
    <updated>2026-10-21T21:15:25Z</updated>
    <author>
      <name>Igor Pavlov</name>
    </author>
    <link rel="edit-media" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.5.0')/$value" />
    <link rel="edit" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.5.0')" />
    <category term="CCR.Website.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" />
    <content type="application/zip" src="https://community.chocolatey.org/api/v2/package/7zip.install/26.5.0" />
    <m:properties xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices">
      <d:Version>26.5.0</d:Version>
      <d:Title>7-Zip (Install)</d:Title>
      <d:Description>7-Zip is a file archiver with a high compression ratio.

## Features

- High compression ratio in [7z format](http://www...</d:Description>
      <d:Tags>7zip zip archiver admin cross-platform cli foss</d:Tags>
      <d:Copyright m:null="true"></d:Copyright>
      <d:Created m:type="Edm.DateTime">2026-10-21T18:11:08.67</d:Created>
      <d:Dependencies>chocolatey-core.extension:1.3.3:</d:Dependencies>
      <d:DownloadCount m:type="Edm.Int32">0</d:DownloadCount>
      <d:VersionDownloadCount m:type="Edm.Int32">116</d:VersionDownloadCount>
      <d:GalleryDetailsUrl>https://community.chocolatey.org/packages/7zip.install/26.5.0</d:GalleryDetailsUrl>
      <d:ReportAbuseUrl>https://community.chocolatey.org/package/ReportAbuse/7zip.install/26.5.0</d:ReportAbuseUrl>
      <d:IconUrl>https://cdn.jsdelivr.net/gh/chocolatey-community/chocolatey-packages@68b91a851cee97e55c748521aa6da6211dd37c98/icons/7zip...</d:IconUrl>
      <d:IsLatestVersion m:type="Edm.Boolean">true</d:IsLatestVersion>
      <d:IsAbsoluteLatestVersion m:type="Edm.Boolean">true</d:IsAbsoluteLatestVersion>
      <d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease>
      <d:Language m:null="true"></d:Language>
      <d:Published m:type="Edm.DateTime">2026-10-21T18:11:08.67</d:Published>
      <d:LicenseUrl>http://www.7-zip.org/license.txt</d:LicenseUrl>
      <d:RequireLicenseAcceptance m:type="Edm.Boolean">false</d:RequireLicenseAcceptance>
      <d:PackageHash>kBgCEpC1s4ReINDdSQpQlKbN6xDNeI7CR1/iit4K0FZQ+7a5jSuz4CRPEs+p7rIJ0igOcv82xQNiYZ3guE0Z2A==</d:PackageHash>
      <d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>
      <d:PackageSize m:type="Edm.Int64">2996507</d:PackageSize>
      <d:ProjectUrl>http://www.7-zip.org/</d:ProjectUrl>
      <d:ReleaseNotes>[Software Changelog](http://www.7-zip.org/history.txt)
[Package Changelog](https://github.com/chocolatey-community/choco...</d:ReleaseNotes>
      <d:ProjectSourceUrl></d:ProjectSourceUrl>
      <d:PackageSourceUrl>https://github.com/chocolatey-community/chocolatey-packages/tree/master/automatic/7zip.install</d:PackageSourceUrl>
      <d:DocsUrl>http://www.7-zip.org/faq.html</d:DocsUrl>
      <d:MailingListUrl>https://sourceforge.net/p/sevenzip/discussion/45797/</d:MailingListUrl>
      <d:BugTrackerUrl>https://sourceforge.net/p/sevenzip/_list/tickets?source=navbar</d:BugTrackerUrl>
      <d:IsApproved m:type="Edm.Boolean">true</d:IsApproved>
      <d:PackageStatus>Approved</d:PackageStatus>
      <d:PackageSubmittedStatus>Ready</d:PackageSubmittedStatus>
      <d:PackageTestResultUrl>https://gist.github.com/choco-bot/4e40a7a383696ec16a32a1ae33ec201f</d:PackageTestResultUrl>
      <d:PackageTestResultStatus>Passing</d:PackageTestResultStatus>
      <d:PackageTestResultStatusDate m:type="Edm.DateTime">2026-10-21T19:00:56.11</d:PackageTestResultStatusDate>
      <d:PackageValidationResultStatus>Passing</d:PackageValidationResultStatus>
      <d:PackageValidationResultDate m:type="Edm.DateTime">2026-10-21T18:47:08.553</d:PackageValidationResultDate>
      <d:PackageCleanupResultDate m:type="Edm.DateTime" m:null="true"></d:PackageCleanupResultDate>
      <d:PackageReviewedDate m:type="Edm.DateTime">2026-10-21T20:16:09.373</d:PackageReviewedDate>
      <d:PackageApprovedDate m:type="Edm.DateTime">2026-10-21T20:16:09.373</d:PackageApprovedDate>
      <d:PackageReviewer></d:PackageReviewer>
      <d:IsDownloadCacheAvailable m:type="Edm.Boolean">false</d:IsDownloadCacheAvailable>
      <d:DownloadCacheStatus>Checked</d:DownloadCacheStatus>
      <d:DownloadCacheDate m:type="Edm.DateTime">2026-10-21T21:18:45.9751755Z</d:DownloadCacheDate>
      <d:DownloadCache m:null="true"></d:DownloadCache>
      <d:PackageScanStatus>Flagged</d:PackageScanStatus>
      <d:PackageScanResultDate m:type="Edm.DateTime">2026-10-21T20:16:09.373</d:PackageScanResultDate>
      <d:PackageScanFlagResult>Note</d:PackageScanFlagResult>
    </m:properties>
  </entry><entry>
    <id>https://community.chocolatey.org/api/v2/Packages(Id='7zip.install',Version='26.4.0')</id>
    <title type="text">7zip.install</title>
    <summary type="text">7-Zip is a file archiver with a high compression ratio.</summary>
    <updated>2026-10-07T13:15:32Z</updated>
    <author>
      <name>Igor Pavlov</name>
    </author>
    <link rel="edit-media" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.4.0')/$value" />
    <link rel="edit" title="V2FeedPackage" href="Packages(Id='7zip.install',Version='26.4.0')" />
    <category term="CCR.Website.V2FeedPackage" scheme="http://schemas.microsoft.com/ado/2007/08/dataservices/scheme" />
    <content type="application/zip" src="https://community.chocolatey.org/api/v2/package/7zip.install/26.4.0" />
    <m:properties xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices">
      <d:Version>26.4.0</d:Version>
      <d:Title>7-Zip (Install)</d:Title>
      <d:Description>7-Zip is a file archiver with a high compression ratio.

## Features

- High compression ratio in [7z format](http://www...</d:Description>
      <d:Tags>7zip zip archiver admin cross-platform cli foss</d:Tags>
      <d:Copyright m:null="true"></d:Copyright>
      <d:Created m:type="Edm.DateTime">2026-10-06T12:11:03.64</d:Created>
      <d:Dependencies>chocolatey-core.extension:1.3.3:</d:Dependencies>
      <d:DownloadCount m:type="Edm.Int32">0</d:DownloadCount>
      <d:VersionDownloadCount m:type="Edm.Int32">150</d:VersionDownloadCount>
      <d:GalleryDetailsUrl>https://community.chocolatey.org/packages/7zip.install/26.4.0</d:GalleryDetailsUrl>
      <d:ReportAbuseUrl>https://community.chocolatey.org/package/ReportAbuse/7zip.install/26.4.0</d:ReportAbuseUrl>
      <d:IconUrl>https://cdn.jsdelivr.net/gh/chocolatey-community/chocolatey-packages@68b91a851cee97e55c748521aa6da6211dd37c98/icons/7zip...</d:IconUrl>
      <d:IsLatestVersion m:type="Edm.Boolean">true</d:IsLatestVersion>
      <d:IsAbsoluteLatestVersion m:type="Edm.Boolean">true</d:IsAbsoluteLatestVersion>
      <d:IsPrerelease m:type="Edm.Boolean">false</d:IsPrerelease>
      <d:Language m:null="true"></d:Language>
      <d:Published m:type="Edm.DateTime">2026-10-06T12:11:03.64</d:Published>
      <d:LicenseUrl>http://www.7-zip.org/license.txt</d:LicenseUrl>
      <d:RequireLicenseAcceptance m:type="Edm.Boolean">false</d:RequireLicenseAcceptance>
      <d:PackageHash>KO9j0l9MlQzVmUexS2MwDa4mUp43J4k/iYW6acoyHuA5lij6qpdYM1Uyrh1D6wt/szGLZEK8Ig5ObKvZ4EmEfQ==</d:PackageHash>
      <d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>
      <d:PackageSize m:type="Edm.Int64">2996636</d:PackageSize>
      <d:ProjectUrl>http://www.7-zip.org/</d:ProjectUrl>
      <d:ReleaseNotes>[Software Changelog](http://www.7-zip.org/history.txt)
[Package Changelog](https://github.com/chocolatey-community/choco...</d:ReleaseNotes>
      <d:ProjectSourceUrl></d:ProjectSourceUrl>
      <d:PackageSourceUrl>https://github.com/chocolatey-community/chocolatey-packages/tree/master/automatic/7zip.install</d:PackageSourceUrl>
      <d:DocsUrl>http://www.7-zip.org/faq.html</d:DocsUrl>
      <d:MailingListUrl>https://sourceforge.net/p/sevenzip/discussion/45797/</d:MailingListUrl>
      <d:BugTrackerUrl>https://sourceforge.net/p/sevenzip/_list/tickets?source=navbar</d:BugTrackerUrl>
      <d:IsApproved m:type="Edm.Boolean">true</d:IsApproved>
      <d:PackageStatus>Approved</d:PackageStatus>
      <d:PackageSubmittedStatus>Ready</d:PackageSubmittedStatus>
      <d:PackageTestResultUrl>https://gist.github.com/choco-bot/e1df0d6426f45fc5d59ab27b43cfedf0</d:PackageTestResultUrl>
      <d:PackageTestResultStatus>Passing</d:PackageTestResultStatus>
      <d:PackageTestResultStatusDate m:type="Edm.DateTime">2026-10-07T11:47:45.47</d:PackageTestResultStatusDate>
      <d:PackageValidationResultStatus>Passing</d:PackageValidationResultStatus>
      <d:PackageValidationResultDate m:type="Edm.DateTime">2026-10-06T12:45:34.207</d:PackageValidationResultDate>
      <d:PackageCleanupResultDate m:type="Edm.DateTime" m:null="true"></d:PackageCleanupResultDate>
      <d:PackageReviewedDate m:type="Edm.DateTime">2026-10-07T12:17:48.723</d:PackageReviewedDate>
      <d:PackageApprovedDate m:type="Edm.DateTime">2026-10-07T12:17:48.723</d:PackageApprovedDate>
      <d:PackageReviewer></d:PackageReviewer>
      <d:IsDownloadCacheAvailable m:type="Edm.Boolean">false</d:IsDownloadCacheAvailable>
      <d:DownloadCacheStatus>Checked</d:DownloadCacheStatus>
      <d:DownloadCacheDate m:type="Edm.DateTime">2026-10-07T13:25:00.1223534Z</d:DownloadCacheDate>
      <d:DownloadCache m:null="true"></d:DownloadCache>
      <d:PackageScanStatus>Flagged</d:PackageScanStatus>
      <d:PackageScanResultDate m:type="Edm.DateTime">2026-10-07T12:17:48.723</d:PackageScanResultDate>
      <d:PackageScanFlagResult>Note</d:PackageScanFlagResult>
    </m:properties>
  </entry><link rel="next" href="https://community.chocolatey.org/api/v2/FindPackagesById?id='7zip.install'&amp;$skiptoken='1758276297637','16.2.0','7zip.install'" /></feed>`

// TestR_NUGET_045_TheUpstreamsFeedPages: the galleries' pages read to their entries, with the ID from d:Id or, as Chocolatey
// writes none, from the Atom title, the address of the package, the hash, a null property, the dependencies as written, and the
// next link by $skip and by $skiptoken.
func TestR_NUGET_045_TheUpstreamsFeedPages(t *testing.T) {
	g, err := ReadFeed([]byte(galleryPage), 1<<20, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Entries) != 3 || g.Base != "https://www.powershellgallery.com/api/v2" {
		t.Fatalf("%d entries, base %q", len(g.Entries), g.Base)
	}
	if want := "https://www.powershellgallery.com/api/v2/FindPackagesById()?id=%27Az.Accounts%27&semVerLevel=2.0.0&$skip=100"; g.Next != want {
		t.Errorf("next %q, want %q", g.Next, want)
	}
	e := g.Entries[0]
	if e.Title != "Az.Accounts" || e.Value("Id") != "Az.Accounts" || e.Value("Version") != "1.0.0" {
		t.Errorf("entry %q %q %q", e.Title, e.Value("Id"), e.Value("Version"))
	}
	if e.ContentType != "application/zip" || e.ContentSrc != "https://www.powershellgallery.com/api/v2/package/Az.Accounts/1.0.0" {
		t.Errorf("content %q %q", e.ContentType, e.ContentSrc)
	}
	if e.Value("PackageHashAlgorithm") != "SHA512" || e.Value("PackageHash") != "WhIH0fwpcuaMpaxi3GcVTSP0kiQgCgXQeicA0unsNBtWcgOQoY84hBhGncZDU1b5SdEbmmC8yQnseT/zffPe9Q==" {
		t.Errorf("hash %q %q", e.Value("PackageHashAlgorithm"), e.Value("PackageHash"))
	}
	if p, ok := e.Properties["IconUrl"]; !ok || !p.Null || e.Value("IconUrl") != "" {
		t.Errorf("a null property: %+v %v", p, ok)
	}
	if e.Value("Published") != "2018-12-18T08:29:37.753" {
		t.Errorf("published %q", e.Value("Published"))
	}

	c, err := ReadFeed([]byte(chocolateyPage), 1<<20, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Entries) != 3 || c.Base != "https://community.chocolatey.org/api/v2/" {
		t.Fatalf("%d entries, base %q", len(c.Entries), c.Base)
	}
	if want := "https://community.chocolatey.org/api/v2/FindPackagesById?id='7zip.install'&$skiptoken='1758276297637','16.2.0','7zip.install'"; c.Next != want {
		t.Errorf("next %q, want %q", c.Next, want)
	}
	e = c.Entries[0]
	if _, ok := e.Properties["Id"]; ok || e.Title != "7zip.install" || e.Value("Version") != "26.6.0" {
		t.Errorf("a Chocolatey entry: title %q, Id %v, version %q", e.Title, e.Properties["Id"], e.Value("Version"))
	}
	if e.Value("Dependencies") != "chocolatey-core.extension:1.3.3:" || e.ContentSrc != "https://community.chocolatey.org/api/v2/package/7zip.install/26.6.0" {
		t.Errorf("dependencies %q, content %q", e.Value("Dependencies"), e.ContentSrc)
	}
	if e.Value("Copyright") != "" || !e.Properties["Copyright"].Null {
		t.Errorf("a null property with an end tag: %+v", e.Properties["Copyright"])
	}
}

// TestR_NUGET_045_TheServiceDocumentOfAV2Feed: both galleries' service documents list the collection Packages; a feed, a service
// without it and a JSON service index are none.
func TestR_NUGET_045_TheServiceDocumentOfAV2Feed(t *testing.T) {
	for doc, base := range map[string]string{
		galleryService:    "https://www.powershellgallery.com/api/v2",
		chocolateyService: "https://community.chocolatey.org/api/v2/",
	} {
		if got, err := ReadService([]byte(doc), 4096); err != nil || got != base {
			t.Errorf("%q %v, want %q", got, err, base)
		}
	}
	for _, doc := range []string{
		`<service xml:base="https://www.example.org/api/v2"/>`,
		`<service xmlns="http://www.w3.org/2007/app"><workspace><collection href="Other"/></workspace></service>`,
		galleryPage,
		`{"version":"3.0.0","resources":[]}`,
	} {
		if _, err := ReadService([]byte(doc), 1<<20); err == nil {
			t.Errorf("%.60s read as a service document", doc)
		}
	}
}

// TestR_NUGET_045_AnUpstreamsFeedIsReadWithinItsBounds: a feed over its bytes, its entries, the nesting or the properties of an
// entry is refused whole, as are a document type declaration, a processing instruction, an entity the decoder does not know, a
// document that is no feed and one that ends inside an element.
func TestR_NUGET_045_AnUpstreamsFeedIsReadWithinItsBounds(t *testing.T) {
	if _, err := ReadFeed([]byte(galleryPage), int64(len(galleryPage))-1, 100, nil); err == nil {
		t.Error("a feed over its byte bound was read")
	}
	if _, err := ReadFeed([]byte(galleryPage), 1<<20, 2, nil); err == nil {
		t.Error("a feed over its entry bound was read")
	}
	if f, err := ReadFeed([]byte(galleryPage), int64(len(galleryPage)), 3, nil); err != nil || len(f.Entries) != 3 {
		t.Errorf("a feed at its bounds: %v", err)
	}
	head := `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">`
	var props strings.Builder
	for i := 0; i <= MaxEntryProperties; i++ {
		props.WriteString("<d:P" + strconv.Itoa(i) + ">x</d:P" + strconv.Itoa(i) + ">")
	}
	for name, doc := range map[string]string{
		"deep":          head + strings.Repeat("<entry>", MaxReadDepth) + strings.Repeat("</entry>", MaxReadDepth) + "</feed>",
		"properties":    head + "<entry><m:properties>" + props.String() + "</m:properties></entry></feed>",
		"a DTD":         `<!DOCTYPE feed [<!ENTITY a "aaaa">]>` + head + "</feed>",
		"an entity":     head + "<entry><title>&a;</title></entry></feed>",
		"a PI":          head + "<?php echo 1 ?></feed>",
		"no feed":       `<service xmlns="http://www.w3.org/2007/app"/>`,
		"not closed":    head + "<entry>",
		"no XML":        `{"versions":["1.0.0"]}`,
		"other charset": `<?xml version="1.0" encoding="utf-16"?>` + head + "</feed>",
	} {
		if _, err := ReadFeed([]byte(doc), 1<<20, 100, nil); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	// XML's own entities are text.
	f, err := ReadFeed([]byte(head+`<entry><title>a&amp;b</title><content src="https://x.test/p?a=1&amp;b=2"/></entry><link rel="next" href="n?a=1&amp;b=2"/></feed>`), 1<<20, 1, nil)
	if err != nil || f.Entries[0].Title != "a&b" || f.Entries[0].ContentSrc != "https://x.test/p?a=1&b=2" || f.Next != "n?a=1&b=2" {
		t.Errorf("%+v %v", f, err)
	}
}

// FuzzReadFeed holds the reader of an upstream's feed and service document to its bounds on any input: it never panics, and what
// it returns holds at most the entries and properties it allows.
func FuzzReadFeed(f *testing.F) {
	for _, s := range []string{galleryPage, chocolateyPage, galleryService, chocolateyService, `<feed xmlns="http://www.w3.org/2005/Atom"/>`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		if feed, err := ReadFeed(doc, 1<<20, 8, nil); err == nil {
			if len(feed.Entries) > 8 {
				t.Fatalf("%d entries", len(feed.Entries))
			}
			for _, e := range feed.Entries {
				if len(e.Properties) > MaxEntryProperties {
					t.Fatalf("%d properties", len(e.Properties))
				}
			}
		}
		_, _ = ReadService(doc, 1<<20)
	})
}

// TestR_NUGET_045_ASearchAnswerCarriesItsCount: the m:count of a search asked with $inlinecount=allpages is read beside the entries;
// a feed without one, or whose count is no number, has none. Microseconds.
func TestR_NUGET_045_ASearchAnswerCarriesItsCount(t *testing.T) {
	const head = `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">`
	for body, want := range map[string]int64{
		head + `<m:count>4711</m:count></feed>`: 4711, head + `</feed>`: -1, head + `<m:count>many</m:count></feed>`: -1,
	} {
		f, err := ReadFeed([]byte(body), 1<<10, 10, nil)
		if err != nil || f.HasCount != (want >= 0) || (want >= 0 && f.Count != want) {
			t.Errorf("%s: %d %v %v", body, f.Count, f.HasCount, err)
		}
	}
}
