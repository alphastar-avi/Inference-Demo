Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;

namespace ToolCall
{
    [ComImport, Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"),
     InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    internal interface IMMDeviceEnumerator
    {
        [PreserveSig] int EnumAudioEndpoints(int flow, uint mask, out IntPtr devices);
        [PreserveSig] int GetDefaultAudioEndpoint(int flow, int role, out IMMDevice device);
    }

    [ComImport, Guid("D666063F-1587-4E43-81F1-B948E807363F"),
     InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    internal interface IMMDevice
    {
        [PreserveSig]
        int Activate(ref Guid iid, uint context, IntPtr parameters,
                     [MarshalAs(UnmanagedType.IUnknown)] out object instance);
    }

    // Declare every vtable slot through GetMute in Windows SDK order.
    [ComImport, Guid("5CDF2C82-841E-4546-9722-0CF74078229A"),
     InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    internal interface IAudioEndpointVolume
    {
        [PreserveSig] int RegisterControlChangeNotify(IntPtr callback);
        [PreserveSig] int UnregisterControlChangeNotify(IntPtr callback);
        [PreserveSig] int GetChannelCount(out uint count);
        [PreserveSig] int SetMasterVolumeLevel(float value, IntPtr eventContext);
        [PreserveSig] int SetMasterVolumeLevelScalar(float value, IntPtr eventContext);
        [PreserveSig] int GetMasterVolumeLevel(out float value);
        [PreserveSig] int GetMasterVolumeLevelScalar(out float value);
        [PreserveSig] int SetChannelVolumeLevel(uint channel, float value, IntPtr eventContext);
        [PreserveSig] int SetChannelVolumeLevelScalar(uint channel, float value, IntPtr eventContext);
        [PreserveSig] int GetChannelVolumeLevel(uint channel, out float value);
        [PreserveSig] int GetChannelVolumeLevelScalar(uint channel, out float value);
        [PreserveSig] int SetMute([MarshalAs(UnmanagedType.Bool)] bool value, IntPtr eventContext);
        [PreserveSig] int GetMute([MarshalAs(UnmanagedType.Bool)] out bool value);
    }

    public static class Audio
    {
        public static string Run(string action, int amount)
        {
            var enumeratorClass = new Guid("BCDE0395-E52F-467C-8E3D-C4579291692E");
            var enumerator = (IMMDeviceEnumerator)Activator.CreateInstance(Type.GetTypeFromCLSID(enumeratorClass));
            IMMDevice device = null;
            object endpoint = null;
            try
            {
                const int render = 0;
                const int multimedia = 1;
                Marshal.ThrowExceptionForHR(enumerator.GetDefaultAudioEndpoint(render, multimedia, out device));
                var iid = typeof(IAudioEndpointVolume).GUID;
                const uint allContexts = 23;
                Marshal.ThrowExceptionForHR(device.Activate(ref iid, allContexts, IntPtr.Zero, out endpoint));
                var volume = (IAudioEndpointVolume)endpoint;

                if (action == "set" || action == "step")
                {
                    int target = action == "step" ? ReadPercent(volume) + amount : amount;
                    target = Math.Max(0, Math.Min(100, target));
                    Marshal.ThrowExceptionForHR(volume.SetMasterVolumeLevelScalar(target / 100f, IntPtr.Zero));
                }
                else if (action == "mute" || action == "unmute")
                {
                    Marshal.ThrowExceptionForHR(volume.SetMute(action == "mute", IntPtr.Zero));
                }
                else if (action != "get")
                {
                    throw new ArgumentException("Unsupported Windows volume action.");
                }

                int current = ReadPercent(volume);
                bool muted;
                Marshal.ThrowExceptionForHR(volume.GetMute(out muted));
                return muted ? String.Format("Output muted ({0}%).", current)
                             : String.Format("Output volume is {0}%.", current);
            }
            finally
            {
                if (endpoint != null) Marshal.ReleaseComObject(endpoint);
                if (device != null) Marshal.ReleaseComObject(device);
                Marshal.ReleaseComObject(enumerator);
            }
        }

        private static int ReadPercent(IAudioEndpointVolume volume)
        {
            float scalar;
            Marshal.ThrowExceptionForHR(volume.GetMasterVolumeLevelScalar(out scalar));
            return (int)Math.Round(scalar * 100, MidpointRounding.AwayFromZero);
        }
    }
}
'@
[ToolCall.Audio]::Run($env:TOOLCALL_ACTION, [int]$env:TOOLCALL_AMOUNT)
