import { Box, Grid } from "@chakra-ui/react";
import Banner from "views/admin/profile/components/Banner";
import General from "views/user/profile/components/General";
import ApartmentList from "views/user/profile/components/ApartmentList";
import banner from "assets/img/auth/banner.png";
import avatar from "assets/img/avatars/avatarSimmmple.png";
import React, { useEffect, useState } from "react";

const API_BASE_URL = process.env.REACT_APP_API_BASE_URL;

export default function Overview() {
  const [resident, setResident] = useState(null);

  useEffect(() => {
    let active = true;
    const fetchHome = async () => {
      try {
        const token = localStorage.getItem("token");
        if (!token) return;
        const response = await fetch(`${API_BASE_URL}/api/user/home`, {
          method: "GET",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
          },
        });
        if (!response.ok) return;
        const data = await response.json();
        if (active && data?.resident) {
          setResident(data.resident);
        }
      } catch (error) {
        console.error("Error fetching admin profile:", error);
      }
    };
    fetchHome();
    return () => {
      active = false;
    };
  }, []);

  return (
    <Box pt={{ base: "130px", md: "80px", xl: "80px" }}>
      <Grid
        templateColumns={{ base: "1fr", lg: "1fr 1fr" }}
        templateRows="auto"
        gap={{ base: "20px", xl: "20px" }}
      >
        <Banner
          gridArea={{ base: "1 / 1 / 2 / 2", lg: "1 / 1 / 2 / 2" }}
          banner={banner}
          avatar={avatar}
          name={resident?.fullName || "Administrator"}
          job="You are Admin"
          posts="17"
          followers="9.7k"
          following="274"
        />
        <General
          gridArea={{ base: "2 / 1 / 3 / 2", lg: "1 / 2 / 2 / 3" }}
          minH="365px"
          pe="20px"
          managed={true}
          resident={resident}
        />
        <ApartmentList
          gridArea={{ base: "3 / 1 / 4 / 2", lg: "2 / 1 / 3 / 3" }}
          managed={true}
          apartmentNumbers={resident?.apartmentNumbers || []}
        />
      </Grid>
    </Box>
  );
}
