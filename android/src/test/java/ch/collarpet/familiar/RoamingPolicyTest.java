package ch.collarpet.familiar;

public final class RoamingPolicyTest {
    private static void check(boolean pass) {
        if (!pass) throw new AssertionError("Roaming display policy violated");
    }
    public static void main(String[] args) {
        check(RoamingPolicy.visible(true,true,false,false));
        check(!RoamingPolicy.visible(false,true,false,false));
        check(!RoamingPolicy.visible(true,false,false,false));
        check(!RoamingPolicy.visible(true,true,true,false));
        check(!RoamingPolicy.visible(true,true,false,true));
        check(RoamingPolicy.normalized(-1,500)==0);
        check(RoamingPolicy.normalized(250,500)==500);
        check(RoamingPolicy.normalized(501,500)==1000);
        check(RoamingPolicy.normalized(0,0)==500);
        check(RoamingPolicy.limit(400,-1)==0);
        check(RoamingPolicy.frameDelay("full",false,false,true)<RoamingPolicy.frameDelay("eco",false,false,true));
        check(RoamingPolicy.frameDelay("full",true,false,true)>RoamingPolicy.frameDelay("full",false,false,true));
        check(RoamingPolicy.frameDelay("full",false,false,false)>RoamingPolicy.frameDelay("full",false,false,true));
        System.out.println("Android roaming permission, visibility, coordinate and cadence policy passed.");
    }
}
