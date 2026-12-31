import {defineStore} from 'pinia';
import {ref} from 'vue';
import {sendAxiosRequest} from "@/utils/common.js";

export const useUserStore = defineStore('user', () => {
    // 开启与退出临时身份都会重新加载当前标签页。
    const viewOnly = Boolean(sessionStorage.getItem('adminView'));
    //用户信息
    const userBean = ref({});
    //用户未读通知
    const userUnreadArr = ref([]);

    const setUser = (userObj) => {
        const user = userObj.user;
        const userToken = userObj.userToken;
        userBean.value = user;
        if (userObj.viewOnly) return;
        localStorage.setItem('userBean', JSON.stringify(user));
        localStorage.setItem('userToken', userToken);
    };

    const resetLocalUser = () => {
        userBean.value = {};
        userUnreadArr.value = [];
        localStorage.removeItem('userBean');
        localStorage.removeItem('userToken');
    };

    const clearUser = async () => {
        if (sessionStorage.getItem('adminView')) return endView();
        try {
            await sendAxiosRequest('/pub-api/login/logout');
        } finally {
            resetLocalUser();
        }
    };

    const initFromLocal = async () => {
        try {
            let result = await sendAxiosRequest('/pub-api/login/checkUserLogin');
            if (result && result.result && !result.isError) {
                setUser(result.result);
                result = await sendAxiosRequest("/pub-api/notice/getNotice", {userCode: userBean.value.code});
                userUnreadArr.value = result.result || [];
                return;
            }
        } catch (error) {
            console.warn('恢复登录状态失败:', error);
        }
        if (sessionStorage.getItem('adminView')) {
            userBean.value = {};
            userUnreadArr.value = [];
            return;
        }
        resetLocalUser();
    };

    const endView = async () => {
        try {
            await sendAxiosRequest('/blog-api/admin/endView');
        } catch {
            // 网络异常时也退出本地视图，服务端临时身份有独立的过期时间。
        } finally {
            sessionStorage.removeItem('adminView');
            window.location.replace('/sso#users');
        }
    };

    return {
        viewOnly,
        userBean,
        userUnreadArr,
        setUser,
        resetLocalUser,
        clearUser,
        endView,
        initFromLocal
    };
});
