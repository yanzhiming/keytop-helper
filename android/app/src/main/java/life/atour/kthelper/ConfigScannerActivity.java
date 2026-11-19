package life.atour.kthelper;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.ImageFormat;
import android.hardware.Camera;
import android.net.Uri;
import android.os.Bundle;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.Gravity;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.LuminanceSource;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.RGBLuminanceSource;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.io.InputStream;
import java.util.Collections;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** System camera UI with offline ZXing decoding; no Play Services or network scanning. */
@SuppressWarnings("deprecation")
public final class ConfigScannerActivity extends Activity implements SurfaceHolder.Callback {
    private static final int CAMERA_PERMISSION=61, PICK_IMAGE=62;
    private final ExecutorService decoder=Executors.newSingleThreadExecutor();
    private Camera camera;
    private SurfaceView preview;
    private TextView hint;
    private boolean resumed, surfaceReady, decoding, completed, destroyed;
    private int cameraId, width, height;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout root=new LinearLayout(this);root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(0xff111111);
        root.setOnApplyWindowInsetsListener((view,insets)->{
            view.setPadding(insets.getSystemWindowInsetLeft(),insets.getSystemWindowInsetTop(),insets.getSystemWindowInsetRight(),insets.getSystemWindowInsetBottom());return insets.consumeSystemWindowInsets();
        });
        TextView title=new TextView(this);title.setText("扫描电脑端配置二维码");title.setTextColor(-1);title.setTextSize(18);title.setPadding(24,24,24,16);root.addView(title);
        FrameLayout frame=new FrameLayout(this);preview=new SurfaceView(this);preview.getHolder().addCallback(this);
        frame.addView(preview,new FrameLayout.LayoutParams(-1,-1,Gravity.CENTER));root.addView(frame,new LinearLayout.LayoutParams(-1,0,1));
        hint=new TextView(this);hint.setText("将完整二维码对准相机，保持清晰；也可选择二维码图片。\n图片和相机画面仅在本机识别。");hint.setTextColor(-1);hint.setPadding(24,16,24,16);root.addView(hint);
        LinearLayout buttons=new LinearLayout(this);Button image=new Button(this);image.setText("选择二维码图片");image.setOnClickListener(v->pickImage());buttons.addView(image,new LinearLayout.LayoutParams(0,-2,1));
        Button cancel=new Button(this);cancel.setText("取消");cancel.setOnClickListener(v->finish());buttons.addView(cancel,new LinearLayout.LayoutParams(0,-2,1));root.addView(buttons);
        setContentView(root);
        if(checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED)requestPermissions(new String[]{Manifest.permission.CAMERA},CAMERA_PERMISSION);
    }
    @Override protected void onResume(){super.onResume();resumed=true;openCamera();}
    @Override protected void onPause(){resumed=false;closeCamera();super.onPause();}
    @Override protected void onDestroy(){destroyed=true;closeCamera();decoder.shutdown();super.onDestroy();}
    @Override public void surfaceCreated(SurfaceHolder holder){surfaceReady=true;openCamera();}
    @Override public void surfaceChanged(SurfaceHolder holder,int format,int w,int h){fitPreview();}
    @Override public void surfaceDestroyed(SurfaceHolder holder){surfaceReady=false;closeCamera();}
    @Override public void onRequestPermissionsResult(int request,String[] permissions,int[] results){super.onRequestPermissionsResult(request,permissions,results);if(request==CAMERA_PERMISSION){if(results.length>0&&results[0]==PackageManager.PERMISSION_GRANTED)openCamera();else hint.setText("未授予相机权限，可选择二维码图片；也可在系统设置中允许相机后重新扫码。");}}
    private void openCamera(){
        if(!resumed||!surfaceReady||completed||camera!=null||checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED)return;
        try{
            int count=Camera.getNumberOfCameras();if(count==0)throw new IllegalStateException("没有相机");cameraId=0;
            for(int i=0;i<count;i++){Camera.CameraInfo info=new Camera.CameraInfo();Camera.getCameraInfo(i,info);if(info.facing==Camera.CameraInfo.CAMERA_FACING_BACK){cameraId=i;break;}}
            camera=Camera.open(cameraId);Camera.Parameters params=camera.getParameters();
            Camera.Size best=null;
            for(Camera.Size size:params.getSupportedPreviewSizes()){
                if(best==null||Math.abs(size.width*size.height-1280*720)<Math.abs(best.width*best.height-1280*720))best=size;
            }
            if(best!=null)params.setPreviewSize(best.width,best.height);
            params.setPreviewFormat(ImageFormat.NV21);
            if(params.getSupportedFocusModes()!=null&&params.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE))params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
            camera.setParameters(params);Camera.Size size=camera.getParameters().getPreviewSize();width=size.width;height=size.height;
            camera.setPreviewDisplay(preview.getHolder());fitPreview();camera.startPreview();nextFrame();
        }catch(Exception failure){closeCamera();hint.setText("无法打开相机，可选择二维码图片，或检查系统相机权限后重试。");}
    }
    private void fitPreview(){
        if(camera==null||width==0||height==0)return;
        Camera.CameraInfo info=new Camera.CameraInfo();Camera.getCameraInfo(cameraId,info);
        int rotation=getWindowManager().getDefaultDisplay().getRotation();int degrees=rotation==Surface.ROTATION_90?90:rotation==Surface.ROTATION_180?180:rotation==Surface.ROTATION_270?270:0;
        int angle=info.facing==Camera.CameraInfo.CAMERA_FACING_FRONT?(360-(info.orientation+degrees)%360)%360:(info.orientation-degrees+360)%360;
        camera.setDisplayOrientation(angle);
        FrameLayout parent=(FrameLayout)preview.getParent();int pw=parent.getWidth(),ph=parent.getHeight();if(pw==0||ph==0)return;
        float ratio=(angle==90||angle==270)?(float)height/width:(float)width/height;
        int vw=pw,vh=Math.round(pw/ratio);if(vh>ph){vh=ph;vw=Math.round(ph*ratio);}
        if(preview.getWidth()!=vw||preview.getHeight()!=vh)preview.setLayoutParams(new FrameLayout.LayoutParams(vw,vh,Gravity.CENTER));
    }
    private void closeCamera(){if(camera!=null){try{camera.setPreviewCallback(null);camera.stopPreview();}catch(Exception ignored){}camera.release();camera=null;}}
    private void nextFrame(){if(camera!=null&&resumed&&!completed&&!decoding)camera.setOneShotPreviewCallback((data,source)->{
        if(data==null||decoding||destroyed)return;decoding=true;final int w=width,h=height;
        decoder.execute(()->{
            String result=null;
            try{result=decode(new PlanarYUVLuminanceSource(data,w,h,0,0,w,h,false));}catch(Exception ignored){}
            final String value=result;runOnUiThread(()->{decoding=false;if(destroyed)return;if(value!=null&&resumed&&camera==source)accept(value);if(!completed&&resumed)preview.postDelayed(this::nextFrame,200);});
        });
    });}
    private static String decode(LuminanceSource source)throws Exception{
        QRCodeReader reader=new QRCodeReader();
        try{return reader.decode(new BinaryBitmap(new HybridBinarizer(source)),Collections.singletonMap(DecodeHintType.TRY_HARDER,Boolean.TRUE)).getText();}finally{reader.reset();}
    }
    private void accept(String text){
        if(!text.startsWith("KTHSET1:")||text.length()>1800){hint.setText("这不是本应用的配置二维码，请扫描电脑端设置生成的二维码。");return;}
        completed=true;closeCamera();setResult(RESULT_OK,new Intent().putExtra("qr",text));finish();
    }
    private void pickImage(){
        try{startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("image/*"),PICK_IMAGE);}
        catch(Exception failure){hint.setText("系统未提供图片选择器，请使用相机扫码。");}
    }
    @Override protected void onActivityResult(int request,int result,Intent data){
        super.onActivityResult(request,result,data);if(request!=PICK_IMAGE||result!=RESULT_OK||data==null)return;
        Uri uri=data.getData();if(uri==null||!"content".equals(uri.getScheme()))return;
        closeCamera();decoding=true;hint.setText("正在识别图片…");
        decoder.execute(()->{
            String text=null;
            try{
                BitmapFactory.Options options=new BitmapFactory.Options();options.inJustDecodeBounds=true;
                try(InputStream in=getContentResolver().openInputStream(uri)){BitmapFactory.decodeStream(in,null,options);}
                if(options.outWidth<=0||options.outHeight<=0)throw new IllegalArgumentException();
                options.inSampleSize=1;while(options.outWidth/options.inSampleSize>2048||options.outHeight/options.inSampleSize>2048)options.inSampleSize*=2;
                options.inJustDecodeBounds=false;Bitmap bitmap;
                try(InputStream in=getContentResolver().openInputStream(uri)){bitmap=BitmapFactory.decodeStream(in,null,options);}
                if(bitmap==null)throw new IllegalArgumentException();
                try{int w=bitmap.getWidth(),h=bitmap.getHeight();int[] pixels=new int[w*h];bitmap.getPixels(pixels,0,w,0,0,w,h);text=decode(new RGBLuminanceSource(w,h,pixels));}finally{bitmap.recycle();}
            }catch(Exception ignored){}
            final String value=text;runOnUiThread(()->{decoding=false;if(destroyed)return;if(value!=null)accept(value);else hint.setText("未识别到二维码，请选择清晰的完整二维码图片或重新扫码。");if(!completed){openCamera();nextFrame();}});
        });
    }
}
