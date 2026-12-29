import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useToast } from "@chakra-ui/react";

const AuthGuard = ({ children, requiredRole }) => {
  const navigate = useNavigate();
  const toast = useToast();
  const [authorized, setAuthorized] = useState(false);

  useEffect(() => {
    const checkAuth = () => {
      const token = localStorage.getItem("token");
      if (!token || isTokenExpired(token)) {
        toast({
          title: "Your login session is outdated!",
          description: "Please login again!",
          status: "warning",
          duration: 3000,
          isClosable: true,
        });
        setAuthorized(false);
        navigate("/auth/sign-in", { replace: true });
        return;
      }

      const role = getTokenRole(token);
      if (requiredRole && role !== requiredRole) {
        // A signed-in user must not be able to open another role's layout.
        setAuthorized(false);
        navigate(role === "ROLE_ADMIN" ? "/admin/data-tables" : "/user/profile", {
          replace: true,
        });
        return;
      }

      setAuthorized(true);
    };

    checkAuth();
    const interval = setInterval(checkAuth, 60000); // Kiểm tra mỗi phút
    return () => clearInterval(interval); // Cleanup khi unmount
  }, [navigate, toast, requiredRole]);

  // Avoid flashing an admin layout before the role check completes.
  if (!authorized) {
    return null;
  }

  return children;
};

export default AuthGuard;

// 🔹 Hàm giải mã payload của JWT
const decodeToken = (token) => {
  try {
    return JSON.parse(atob(token.split(".")[1]));
  } catch (e) {
    return null;
  }
};

const getTokenRole = (token) => {
  const payload = decodeToken(token);
  return payload ? payload.role : null;
};

// 🔹 Hàm kiểm tra token hết hạn
const isTokenExpired = (token) => {
  const payload = decodeToken(token);
  if (!payload || !payload.exp) {
    return true; // Token không hợp lệ => coi như hết hạn
  }
  return payload.exp * 1000 < Date.now(); // So sánh thời gian hết hạn với thời gian hiện tại
};
